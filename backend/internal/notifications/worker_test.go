package notifications

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
)

func TestPushOutboxRetryAndReceipt(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable migrated database")
	}
	ctx := t.Context()
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var businessID, userID int64
	token := fmt.Sprintf("ExpoPushToken[worker-%d]", time.Now().UnixNano())
	err = db.QueryRow(ctx, `
		WITH b AS (INSERT INTO businesses (name) VALUES ('Push worker test') RETURNING id),
		u AS (INSERT INTO users (email, password_hash) VALUES ($1, 'test') RETURNING id),
		m AS (INSERT INTO business_memberships (business_id, user_id, role)
			SELECT b.id, u.id, 'owner' FROM b, u RETURNING business_id, id),
		f AS (INSERT INTO weekly_forecasts (business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents, created_at)
			SELECT id, '2025-01-06', 0, 1, 0, 100, '2025-01-05' FROM b RETURNING business_id, week_start),
		a AS (INSERT INTO weekly_forecast_alerts (business_id, week_start, visits_below_expected, revenue_below_expected)
			SELECT business_id, week_start, true, false FROM f RETURNING business_id, week_start),
		r AS (INSERT INTO weekly_forecast_alert_receipts (business_id, week_start, membership_id, notified_at)
			SELECT a.business_id, a.week_start, m.id, now() FROM a JOIN m USING (business_id)
			RETURNING business_id, week_start, membership_id),
		t AS (INSERT INTO push_tokens (user_id, token, platform)
			SELECT id, $2, 'android' FROM u RETURNING token),
		o AS (INSERT INTO push_outbox (business_id, week_start, membership_id, token, next_attempt_at)
			SELECT r.business_id, r.week_start, r.membership_id, t.token, '-infinity' FROM r, t)
		SELECT b.id, u.id FROM b, u`, fmt.Sprintf("push-worker-%d@example.test", time.Now().UnixNano()), token).
		Scan(&businessID, &userID)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		var result int
		if err := db.QueryRow(ctx, sql, args...).Scan(&result); err != nil {
			t.Fatal(err)
		}
	}
	defer exec("DELETE FROM users WHERE id = $1 RETURNING 1", userID)
	defer exec("DELETE FROM businesses WHERE id = $1 RETURNING 1", businessID)

	sends := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-credential" {
			t.Error("missing Expo authorization")
		}
		switch r.URL.Path {
		case "/send":
			var body struct {
				To   string
				Data struct {
					BusinessID int64  `json:"business_id"`
					WeekStart  string `json:"week_start"`
				}
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.To != token ||
				body.Data.BusinessID != businessID || body.Data.WeekStart != "2025-01-06" {
				t.Error("unexpected Expo payload")
			}
			sends++
			if sends <= 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, token)
				return
			}
			fmt.Fprint(w, `{"data":{"status":"ok","id":"test-ticket"}}`)
		case "/getReceipts":
			fmt.Fprint(w, `{"data":{"test-ticket":{"status":"error","details":{"error":"DeviceNotRegistered"}}}}`)
		default:
			t.Error("unexpected Expo endpoint")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	expo := expoClient{client: server.Client(), endpoint: server.URL, accessToken: "test-credential"}
	deliver := func() {
		t.Helper()
		if found, err := deliverNext(ctx, db, expo); err != nil || !found {
			t.Fatalf("delivery did not process record: %t, %v", found, err)
		}
	}
	state := func(want string, wantAttempts int) {
		t.Helper()
		var status string
		var attempts int
		var deferred bool
		err := db.QueryRow(ctx, `SELECT status, attempts, next_attempt_at > now()
			FROM push_outbox WHERE business_id = $1`, businessID).Scan(&status, &attempts, &deferred)
		if err != nil || status != want || attempts != wantAttempts || !deferred {
			t.Fatalf("unexpected outbox state: %s, %d, %t, %v", status, attempts, deferred, err)
		}
	}
	due := func() {
		exec(`UPDATE push_outbox SET next_attempt_at = '-infinity' WHERE business_id = $1 RETURNING 1`, businessID)
	}
	t.Run("redacts push tokens on database errors", func(t *testing.T) {
		ddl := func(statement string) {
			t.Helper()
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, statement); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
		ddl(fmt.Sprintf(`ALTER TABLE push_outbox ADD CONSTRAINT test_outbox_log_redaction
			CHECK (business_id <> %d OR status <> 'failed') NOT VALID`, businessID))
		defer ddl("ALTER TABLE push_outbox DROP CONSTRAINT test_outbox_log_redaction")

		var logs bytes.Buffer
		original := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		defer slog.SetDefault(original)
		if processNext(ctx, db, expo) {
			t.Fatal("worker reported success despite the database error")
		}
		if !strings.Contains(logs.String(), "push outbox processing failed") {
			t.Fatal("push worker did not log the database error")
		}
		if strings.Contains(logs.String(), token) || strings.Contains(logs.String(), expo.accessToken) {
			t.Fatal("push worker logged a device token or Expo access token")
		}
	})
	if t.Failed() {
		return
	}
	deliver()
	state("failed", 1)
	due()
	deliver()
	state("sent", 2)
	due()
	deliver()
	var remaining int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM push_tokens WHERE user_id = $1", userID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("invalid token was not removed: %d, %v", remaining, err)
	}
}

func TestSessionPushPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Body    string         `json:"body"`
			To      string         `json:"to"`
			Channel string         `json:"channelId"`
			Data    map[string]any `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if !strings.Contains(request.Body, "Müşteriyi seçmek") || r.URL.Path != "/send" || request.To != "assigned-device" || request.Channel != "sessions" ||
			len(request.Data) != 3 || request.Data["type"] != "service_session" ||
			request.Data["business_id"] != float64(6) || request.Data["session_id"] != float64(8) {
			t.Error("unexpected session notification")
		}
		fmt.Fprint(w, `{"data":{"status":"ok","id":"session-ticket"}}`)
	}))
	defer server.Close()
	client := expoClient{client: server.Client(), endpoint: server.URL}
	if ticket, failure := client.send(t.Context(), delivery{unmatched: true, businessID: 6, sessionID: 8, token: "assigned-device"}); ticket != "session-ticket" || failure != "" {
		t.Fatalf("unexpected session ticket: %q %q", ticket, failure)
	}
}
