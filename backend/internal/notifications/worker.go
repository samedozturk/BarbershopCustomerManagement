package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"barbershop/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

const (
	expoEndpoint = "https://exp.host/--/api/v2/push"
	maxAttempts  = 5
)

type delivery struct {
	id, businessID, sessionID int64
	token, week               string
	receiptID                 string
	receiptChecks             int
	unmatched                 bool
	attempts                  int
}

type expoClient struct {
	client      *http.Client
	endpoint    string
	accessToken string
}

type expoResult struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Details struct {
		Error string `json:"error"`
	} `json:"details"`
}

func Run(ctx context.Context, db *database.DB, accessToken string) {
	expo := expoClient{client: &http.Client{Timeout: 10 * time.Second}, endpoint: expoEndpoint, accessToken: accessToken}
	for ctx.Err() == nil {
		if processNext(ctx, db, expo) {
			continue
		}
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
}

func processNext(ctx context.Context, db *database.DB, expo expoClient) bool {
	found, err := deliverNext(ctx, db, expo)
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "push outbox processing failed")
	}
	return found && err == nil
}

func deliverNext(ctx context.Context, db *database.DB, expo expoClient) (bool, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())

	var d delivery
	// Lock the token while sending so it cannot be deleted or reassigned to another account.
	err = tx.QueryRow(ctx, `
		SELECT o.id, o.business_id, COALESCE(o.week_start::text, ''), COALESCE(o.session_id, 0), t.token, o.attempts, COALESCE(o.receipt_id, ''), o.receipt_attempts,
 EXISTS(SELECT 1 FROM service_sessions ss WHERE ss.business_id=o.business_id AND ss.id=o.session_id
 AND ss.event_id IS NOT NULL AND ss.suggested_customer_id IS NULL AND ss.match_reason IN ('no_match','insufficient_samples','match_unavailable'))
  FROM push_outbox o
		JOIN push_tokens t ON t.token = o.token
		JOIN business_memberships m ON m.id = o.membership_id AND m.user_id = t.user_id
		WHERE m.removed_at IS NULL AND m.business_id = o.business_id
          AND ((o.session_id IS NULL AND m.role = 'owner') OR EXISTS (
              SELECT 1 FROM service_sessions s WHERE s.business_id=o.business_id AND s.id=o.session_id
                AND s.assigned_membership_id=m.id AND (o.receipt_id IS NOT NULL OR (
                  s.status='pending' AND s.review_reason IS NULL AND (s.return_hold_until IS NULL OR s.return_hold_until<=now())
                  AND (NOT s.awaits_next OR s.created_at <= now()-interval '24 hours')
                  AND NOT EXISTS (SELECT 1 FROM service_sessions child
                    WHERE child.business_id=s.business_id AND child.previous_event_id=s.event_id)
                ))
          ))
		  AND o.next_attempt_at <= now()
		  AND ((o.status <> 'sent' AND o.attempts < $1) OR o.receipt_id IS NOT NULL)
		ORDER BY o.next_attempt_at, o.id
		LIMIT 1 FOR UPDATE OF t, o SKIP LOCKED`, maxAttempts).
		Scan(&d.id, &d.businessID, &d.week, &d.sessionID, &d.token, &d.attempts, &d.receiptID, &d.receiptChecks, &d.unmatched)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if d.receiptID != "" {
		err = checkReceipt(ctx, tx, expo, d)
	} else {
		receiptID, failure := expo.send(ctx, d)
		switch failure {
		case "":
			_, err = tx.Exec(ctx, `UPDATE push_outbox SET status = 'sent', sent_at = now(), last_error = NULL,
				attempts = attempts + 1, receipt_id = $2, next_attempt_at = now() + interval '15 minutes' WHERE id = $1`, d.id, receiptID)
		case "DeviceNotRegistered":
			_, err = tx.Exec(ctx, `DELETE FROM push_tokens WHERE token = $1`, d.token)
		default:
			delaySeconds := 30 << d.attempts
			if d.sessionID != 0 {
				delays := [...]int{30, 120, 600, 600, 600}
				delaySeconds = delays[d.attempts]
			}
			_, err = tx.Exec(ctx, `UPDATE push_outbox SET status = 'failed', last_error = $2, attempts = attempts + 1,
				next_attempt_at = now() + make_interval(secs => $3::double precision) WHERE id = $1`, d.id, failure, float64(delaySeconds))
		}
	}
	if err != nil {
		return true, err
	}
	return true, tx.Commit(ctx)
}

func checkReceipt(ctx context.Context, tx pgx.Tx, expo expoClient, d delivery) error {
	var response struct {
		Data map[string]expoResult `json:"data"`
	}
	failure := expo.post(ctx, "/getReceipts", map[string][]string{"ids": {d.receiptID}}, &response)
	if result, exists := response.Data[d.receiptID]; exists && failure == "" {
		switch {
		case result.Status == "ok":
			_, err := tx.Exec(ctx, `UPDATE push_outbox SET receipt_id = NULL WHERE id = $1`, d.id)
			return err
		case result.Details.Error == "DeviceNotRegistered":
			_, err := tx.Exec(ctx, `DELETE FROM push_tokens WHERE token = $1`, d.token)
			return err
		default:
			_, err := tx.Exec(ctx, `UPDATE push_outbox SET status = 'failed', last_error = 'expo_receipt',
				receipt_id = NULL, attempts = $2 WHERE id = $1`, d.id, maxAttempts)
			return err
		}
	}
	if d.receiptChecks+1 >= maxAttempts {
		_, err := tx.Exec(ctx, `UPDATE push_outbox SET receipt_id = NULL, last_error = 'receipt_unavailable' WHERE id = $1`, d.id)
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE push_outbox SET receipt_attempts = receipt_attempts + 1,
		next_attempt_at = now() + interval '15 minutes' WHERE id = $1`, d.id)
	return err
}

func (e expoClient) send(ctx context.Context, d delivery) (string, string) {
	payload := struct {
		To        string         `json:"to"`
		Title     string         `json:"title"`
		Body      string         `json:"body"`
		ChannelID string         `json:"channelId"`
		Data      map[string]any `json:"data"`
	}{
		To: d.token, Title: "Haftalık uyarı", Body: "İşletmen için yeni bir haftalık uyarı var.",
		ChannelID: "alerts", Data: map[string]any{"business_id": d.businessID, "week_start": d.week},
	}
	if d.sessionID != 0 {
		payload.Title, payload.Body = "Yeni oturum onay bekliyor", "Oturumu incelemek için dokun."
		if d.unmatched {
			payload.Body = "Yüz eşleşmesi bulunamadı. Müşteriyi seçmek için dokun."
		}
		payload.ChannelID = "sessions"
		payload.Data = map[string]any{"type": "service_session", "business_id": d.businessID, "session_id": d.sessionID}
	}
	var ticket struct {
		Data expoResult `json:"data"`
	}
	if failure := e.post(ctx, "/send", payload, &ticket); failure != "" {
		return "", failure
	}
	if ticket.Data.Status == "ok" && ticket.Data.ID != "" {
		return ticket.Data.ID, ""
	}
	if ticket.Data.Details.Error == "DeviceNotRegistered" {
		return "", "DeviceNotRegistered"
	}
	return "", "expo_ticket"
}

func (e expoClient) post(ctx context.Context, path string, payload, result any) string {
	body, err := json.Marshal(payload)
	if err != nil {
		return "payload"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return "request"
	}
	request.Header.Set("Content-Type", "application/json")
	if e.accessToken != "" {
		request.Header.Set("Authorization", "Bearer "+e.accessToken)
	}
	response, err := e.client.Do(request)
	if err != nil {
		return "transport"
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "expo_http"
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(result); err != nil {
		return "expo_response"
	}
	return ""
}
