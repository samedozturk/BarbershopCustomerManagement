package visits

import (
	"context"

	"barbershop/internal/customers"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type store interface {
	Begin(context.Context) (pgx.Tx, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type newCustomer struct {
	Name  string  `json:"name"`
	Phone *string `json:"phone"`
}

type quickService struct {
	ID    int64  `json:"service_id"`
	Name  string `json:"name"`
	Price string `json:"price"`
}

// Never offer a partial visit when a service was retired.
const quickServicesSQL = `(SELECT CASE WHEN bool_and(s.active) THEN
 jsonb_agg(jsonb_build_object('service_id',s.id,'name',s.name,'price',s.current_price::text) ORDER BY s.id) END
 FROM visit_services vs JOIN services s ON s.business_id=vs.business_id AND s.id=vs.service_id
 WHERE vs.business_id=c.business_id AND vs.visit_id=(
 SELECT v.id FROM visits v WHERE v.business_id=c.business_id AND v.customer_id=c.id
 AND v.cancelled_at IS NULL AND v.visited_at<=now() AND (m.role='owner' OR v.employee_membership_id=m.id)
 ORDER BY v.visited_at DESC,v.id DESC LIMIT 1))`

type confirmInput struct {
	Quick       []quickService `json:"quick_services,omitempty"`
	Revision    int            `json:"session_revision,omitempty"`
	CreateGuest bool           `json:"create_guest"`
	CustomerID  *int64         `json:"customer_id"`
	NewCustomer *newCustomer   `json:"new_customer"`
	Services    []int64        `json:"service_ids"`
}

type createSessionInput struct {
	CameraKey           string `json:"camera_key"`
	StartedAt           string `json:"started_at"`
	EndedAt             string `json:"ended_at"`
	SuggestedCustomerID *int64 `json:"suggested_customer_id"`
}

type sessionCandidate struct {
	ID      int64  `json:"customer_id"`
	Name    string `json:"name"`
	IsGuest bool   `json:"is_guest"`
}

type sessionItem struct {
	ServiceScore          *int               `json:"service_score,omitempty"`
	ReviewReason          *string            `json:"review_reason,omitempty"`
	Quick                 []quickService     `json:"quick_services,omitempty"`
	Revision              int                `json:"session_revision"`
	MatchReason           string             `json:"match_reason"`
	SamplesAvailable      bool               `json:"samples_available"`
	PreviousSessionID     *int64             `json:"previous_session_id,omitempty"`
	BoundaryReview        string             `json:"boundary_review"`
	Candidates            []sessionCandidate `json:"candidates"`
	ID                    int64              `json:"session_id"`
	SuggestedCustomerID   *int64             `json:"suggested_customer_id,omitempty"`
	SuggestedCustomerName *string            `json:"suggested_customer_name,omitempty"`
	StartedAt             string             `json:"started_at"`
	EndedAt               string             `json:"ended_at"`
	CreatedAt             string             `json:"created_at"`
}

type visitHistoryItem struct {
	VisitID       int64           `json:"visit_id"`
	CustomerID    int64           `json:"customer_id"`
	Customer      string          `json:"customer_name"`
	VisitedAt     string          `json:"visited_at"`
	TotalAmount   string          `json:"total_amount"`
	Services      json.RawMessage `json:"services"`
	CanEdit       bool            `json:"can_edit"`
	CanRateReturn bool            `json:"can_rate_return"`
}

type visitHistoryPage struct {
	Items    []visitHistoryItem `json:"items"`
	Page     int64              `json:"page"`
	PageSize int64              `json:"page_size"`
	Total    int64              `json:"total"`
}

type repository struct{ db store }

func (r repository) listVisits(ctx context.Context, businessID, userID int64, customerID *int64, page, pageSize int64, bounds visitDateBounds) (visitHistoryPage, error) {
	result := visitHistoryPage{Items: []visitHistoryItem{}, Page: page, PageSize: pageSize}
	var memberID int64
	var role string
	if err := r.db.QueryRow(ctx, `SELECT id, role FROM business_memberships
		WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL`, businessID, userID).Scan(&memberID, &role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return result, errNotMember
		}
		return result, err
	}
	if customerID != nil {
		var exists bool
		if err := r.db.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM customers c WHERE c.business_id = $1 AND c.id = $2 AND c.deleted_at IS NULL
			AND ($3 = 'owner' OR c.created_by_membership_id = $4 OR EXISTS (
				SELECT 1 FROM visits v WHERE v.business_id = c.business_id AND v.customer_id = c.id
				AND v.employee_membership_id = $4 AND v.cancelled_at IS NULL)))`, businessID, *customerID, role, memberID).Scan(&exists); err != nil {
			return result, err
		}
		if !exists {
			return result, errNotFound
		}
	}
	// Share the scope between the count and the page so filters affect both.
	const scope = `v.business_id = $1 AND v.cancelled_at IS NULL
		AND ($2::bigint IS NULL OR v.customer_id = $2)
		AND ($3 = 'owner' OR v.employee_membership_id = $4::bigint)
		AND (NULLIF($5::text, '') IS NULL OR (
			v.visited_at >= (NULLIF($5, '')::date::timestamp AT TIME ZONE 'Europe/Istanbul')
			AND v.visited_at < (NULLIF($6::text, '')::date::timestamp AT TIME ZONE 'Europe/Istanbul')))`
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM visits v WHERE `+scope,
		businessID, customerID, role, memberID, bounds.from, bounds.to).Scan(&result.Total); err != nil {
		return result, err
	}
	offset := (page - 1) * pageSize
	rows, err := r.db.Query(ctx, `
		SELECT v.id, c.id, c.name, v.visited_at::text,
		       COALESCE(SUM(vs.price), 0)::text,
		       COALESCE(json_agg(json_build_object('service_id', s.id, 'name', s.name, 'price', vs.price::text) ORDER BY s.id) FILTER (WHERE s.id IS NOT NULL), '[]'::json)::text,
		       ($3 = 'owner' OR v.employee_membership_id IS NOT DISTINCT FROM $4::bigint),
		       (v.employee_membership_id IS NOT DISTINCT FROM $4::bigint AND c.deleted_at IS NULL)
		FROM visits v
		JOIN customers c ON c.business_id = v.business_id AND c.id = v.customer_id
		LEFT JOIN visit_services vs ON vs.business_id = v.business_id AND vs.visit_id = v.id
		LEFT JOIN services s ON s.business_id = vs.business_id AND s.id = vs.service_id
		WHERE `+scope+`
		GROUP BY v.id, c.id, c.name, v.visited_at
		ORDER BY v.visited_at DESC, v.id DESC
		LIMIT $7 OFFSET $8`, businessID, customerID, role, memberID, bounds.from, bounds.to, pageSize, offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item visitHistoryItem
		var services string
		if err := rows.Scan(&item.VisitID, &item.CustomerID, &item.Customer, &item.VisitedAt, &item.TotalAmount, &services, &item.CanEdit, &item.CanRateReturn); err != nil {
			return result, err
		}
		item.Services = json.RawMessage(services)
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

func (r repository) createManualVisit(ctx context.Context, businessID, userID int64, input confirmInput) (int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var membershipID int64
	var role string
	err = tx.QueryRow(ctx, `SELECT id, role FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL FOR SHARE`, businessID, userID).Scan(&membershipID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errNotMember
	}
	if err != nil {
		return 0, err
	}
	customerID, err := resolveCustomer(ctx, tx, businessID, membershipID, role, input)
	if err != nil {
		return 0, err
	}
	prices, err := activeServicePrices(ctx, tx, businessID, input.Services)
	if err != nil {
		return 0, err
	}
	var visitID int64
	if err := tx.QueryRow(ctx, `INSERT INTO visits (business_id, customer_id, employee_membership_id) VALUES ($1, $2, $3) RETURNING id`, businessID, customerID, membershipID).Scan(&visitID); err != nil {
		return 0, err
	}
	if err := insertVisitServices(ctx, tx, businessID, visitID, input.Services, prices); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return visitID, nil
}

func (r repository) createSession(ctx context.Context, businessID, userID int64, startedAt, endedAt time.Time, cameraKey string, suggestedCustomerID *int64) (int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var membershipID int64
	err = tx.QueryRow(ctx, `SELECT id FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND role = 'owner' AND removed_at IS NULL FOR SHARE`, businessID, userID).Scan(&membershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errNotMember
	}
	if err != nil {
		return 0, err
	}
	if suggestedCustomerID != nil {
		if _, err := resolveCustomer(ctx, tx, businessID, membershipID, "owner", confirmInput{CustomerID: suggestedCustomerID}); err != nil {
			return 0, err
		}
	}
	var assignee int64
	err = tx.QueryRow(ctx, `SELECT m.id FROM service_chairs sc
		JOIN business_memberships m ON m.business_id = sc.business_id AND m.id = sc.membership_id
		WHERE sc.business_id = $1 AND sc.camera_key = $2 AND m.removed_at IS NULL
		FOR SHARE OF sc, m`, businessID, cameraKey).Scan(&assignee)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errCameraNotAssigned
	}
	if err != nil {
		return 0, err
	}
	var sessionID int64
	err = tx.QueryRow(ctx, `INSERT INTO service_sessions (business_id, suggested_customer_id, started_at, ended_at, assigned_membership_id)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, businessID, suggestedCustomerID, startedAt, endedAt, assignee).Scan(&sessionID)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return sessionID, nil
}

func resolveCustomer(ctx context.Context, tx pgx.Tx, businessID, membershipID int64, role string, input confirmInput) (int64, error) {
	if input.CreateGuest {
		guest, err := customers.CreateGuest(ctx, tx, businessID, membershipID)
		return guest.ID, err
	}
	if input.CustomerID != nil {
		var customerID int64
		err := tx.QueryRow(ctx, `SELECT c.id FROM customers c WHERE c.business_id = $1 AND c.id = $2 AND c.deleted_at IS NULL
			AND ($3 = 'owner' OR c.created_by_membership_id = $4 OR EXISTS (SELECT 1 FROM visits v WHERE v.business_id = c.business_id AND v.customer_id = c.id
				AND v.employee_membership_id = $4 AND v.cancelled_at IS NULL)) FOR NO KEY UPDATE`, businessID, *input.CustomerID, role, membershipID).Scan(&customerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errNotFound
		}
		return customerID, err
	}
	var customerID int64
	err := tx.QueryRow(ctx, `INSERT INTO customers (business_id, name, phone) VALUES ($1, $2, NULLIF($3::text, '')) RETURNING id`, businessID, input.NewCustomer.Name, input.NewCustomer.Phone).Scan(&customerID)
	return customerID, err
}

func activeServicePrices(ctx context.Context, tx pgx.Tx, businessID int64, serviceIDs []int64) (map[int64]string, error) {
	rows, err := tx.Query(ctx, `SELECT id, current_price::text FROM services WHERE business_id = $1 AND active AND id = ANY($2) ORDER BY id FOR SHARE`, businessID, serviceIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prices := make(map[int64]string, len(serviceIDs))
	for rows.Next() {
		var id int64
		var price string
		if err := rows.Scan(&id, &price); err != nil {
			return nil, err
		}
		prices[id] = price
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(prices) != len(serviceIDs) {
		return nil, errNotFound
	}
	return prices, nil
}

func insertVisitServices(ctx context.Context, tx pgx.Tx, businessID, visitID int64, serviceIDs []int64, prices map[int64]string) error {
	for _, id := range serviceIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO visit_services (business_id, visit_id, service_id, price) VALUES ($1, $2, $3, $4)`, businessID, visitID, id, prices[id]); err != nil {
			return err
		}
	}
	return nil
}

func (r repository) listSessions(ctx context.Context, businessID, userID int64, archived bool) ([]sessionItem, error) {
	var member bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL)`, businessID, userID).Scan(&member); err != nil {
		return nil, err
	}
	if !member {
		return nil, errNotMember
	}
	rows, err := r.db.Query(ctx, `
		SELECT ss.id, c.id, c.name, ss.started_at::text, ss.ended_at::text, ss.created_at::text, p.id, COALESCE(ss.match_reason,''), ss.revision, ss.service_score, ss.review_reason,
            CASE WHEN p.id IS NOT NULL THEN
                CASE WHEN p.previous_event_id IS NULL THEN 'review' ELSE 'waiting' END
            WHEN ss.return_hold_until>now() THEN 'return_waiting'
            WHEN ss.awaits_next AND (ss.created_at>now()-interval '24 hours' OR EXISTS (
                SELECT 1 FROM service_sessions child WHERE child.business_id=ss.business_id AND child.previous_event_id=ss.event_id
                AND child.assigned_membership_id=ss.assigned_membership_id)) THEN 'waiting' ELSE 'none' END,
            COALESCE((SELECT jsonb_agg(jsonb_build_object('customer_id',c.id,'name',c.name,'is_guest',c.is_guest) ORDER BY sc.rank)
               FROM service_session_candidates sc JOIN customers c ON c.business_id=sc.business_id AND c.id=sc.customer_id
               WHERE sc.business_id=ss.business_id AND sc.session_id=ss.id AND c.deleted_at IS NULL
               AND `+customers.VisibleCustomerSQL+`), '[]'::jsonb),
 CASE WHEN ss.event_id IS NOT NULL AND ss.match_reason='strong' AND c.id IS NOT NULL THEN `+quickServicesSQL+` END
  FROM service_sessions ss
		LEFT JOIN service_sessions p ON p.business_id=ss.business_id AND p.event_id=ss.previous_event_id
            AND p.status='pending' AND p.assigned_membership_id=ss.assigned_membership_id AND p.source_assignment_id=ss.source_assignment_id
        LEFT JOIN customers c ON c.business_id = ss.business_id AND c.id = ss.suggested_customer_id AND c.deleted_at IS NULL
            AND (ss.event_id IS NULL OR EXISTS (
                SELECT 1 FROM business_memberships assigned WHERE assigned.id=ss.assigned_membership_id
                AND assigned.business_id=ss.business_id AND (assigned.role='owner' OR c.created_by_membership_id=assigned.id
                OR EXISTS (SELECT 1 FROM visits v WHERE v.business_id=c.business_id AND v.customer_id=c.id
                    AND v.employee_membership_id=assigned.id AND v.cancelled_at IS NULL))))
        JOIN business_memberships m ON m.business_id = ss.business_id AND m.id = ss.assigned_membership_id
		WHERE ss.business_id = $1 AND ss.status = 'pending' AND (ss.return_hold_until IS NULL OR ss.return_hold_until<=now()) AND m.user_id = $2 AND m.removed_at IS NULL
		AND (ss.review_reason IS NOT NULL AND ss.ended_at-ss.started_at < interval '5 minutes'
             AND ss.ended_at <= now()-interval '15 minutes' AND NOT (`+boundaryBlockedSQL+`)) = $3::boolean
		ORDER BY CASE WHEN $3 THEN ss.created_at END DESC, ss.created_at, ss.id`, businessID, userID, archived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]sessionItem, 0)
	for rows.Next() {
		var item sessionItem
		var suggestedID *int64
		var suggestedName *string
		if err := rows.Scan(&item.ID, &suggestedID, &suggestedName, &item.StartedAt, &item.EndedAt, &item.CreatedAt, &item.PreviousSessionID, &item.MatchReason, &item.Revision, &item.ServiceScore, &item.ReviewReason, &item.BoundaryReview, &item.Candidates, &item.Quick); err != nil {
			return nil, err
		}
		if item.BoundaryReview != "none" {
			item.Quick = nil
		}
		switch {
		case suggestedID != nil:
			item.MatchReason = "strong"
		case len(item.Candidates) != 0:
			item.MatchReason = "ambiguous"
		case item.MatchReason != "insufficient_samples" && item.MatchReason != "match_unavailable":
			item.MatchReason = "no_match"
		}
		item.SamplesAvailable = customers.SessionFacesAvailable(businessID, item.ID)
		item.SuggestedCustomerID = suggestedID
		item.SuggestedCustomerName = suggestedName
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r repository) confirmSession(ctx context.Context, businessID, userID, sessionID int64, input confirmInput) (int64, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var membershipID int64
	var role string
	err = tx.QueryRow(ctx, `SELECT id, role FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL FOR SHARE`, businessID, userID).Scan(&membershipID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, errNotMember
	}
	if err != nil {
		return 0, false, err
	}
	var status string
	var blocked bool
	var revision int
	var endedAt time.Time
	var suggestedID *int64
	var workerEvent, strong bool
	err = tx.QueryRow(ctx, `SELECT status, ended_at, suggested_customer_id, event_id IS NOT NULL, COALESCE(match_reason='strong',false), revision, `+boundaryBlockedSQL+` FROM service_sessions ss
		WHERE business_id = $1 AND id = $2 AND assigned_membership_id = $3 FOR UPDATE`, businessID, sessionID, membershipID).Scan(&status, &endedAt, &suggestedID, &workerEvent, &strong, &revision, &blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, errNotFound
	}
	if err != nil {
		return 0, false, err
	}
	if status != "pending" || blocked || input.Revision != revision {
		return 0, false, errNotPending
	}
	if input.Quick != nil && (!workerEvent || !strong || suggestedID == nil || input.CustomerID == nil || *suggestedID != *input.CustomerID || len(input.Quick) != len(input.Services)) {
		return 0, false, errNotPending
	}
	var customerID int64
	if !workerEvent && input.CustomerID != nil && suggestedID != nil && *input.CustomerID == *suggestedID {
		// The inference service may link the assigned barber to a first-time customer.
		err = tx.QueryRow(ctx, `SELECT id FROM customers WHERE business_id = $1 AND id = $2
			AND deleted_at IS NULL FOR SHARE`, businessID, *suggestedID).Scan(&customerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, errNotFound
		}
	} else {
		customerID, err = resolveCustomer(ctx, tx, businessID, membershipID, role, input)
	}
	if err != nil {
		return 0, false, err
	}
	faceSaved := false
	if input.CreateGuest || input.NewCustomer != nil {
		faceSaved, err = customers.SaveSessionFaces(ctx, tx, businessID, sessionID, customerID)
	} else if workerEvent && strong && suggestedID != nil && customerID == *suggestedID {
		// Optional profile maintenance must not prevent a valid service from being booked.
		nested, beginErr := tx.Begin(ctx)
		if beginErr != nil {
			return 0, false, beginErr
		}
		faceSaved, err = customers.LearnConfirmedFace(ctx, nested, businessID, sessionID, customerID)
		if err != nil {
			slog.WarnContext(ctx, "camera profile update skipped")
			faceSaved = false
			err = nested.Rollback(ctx)
		} else {
			err = nested.Commit(ctx)
		}
	}
	if err != nil {
		return 0, false, err
	}
	prices, err := activeServicePrices(ctx, tx, businessID, input.Services)
	if input.Quick != nil && errors.Is(err, errNotFound) {
		return 0, false, errNotPending
	}
	if err != nil {
		return 0, false, err
	}
	if input.Quick != nil {
		var current []quickService
		err = tx.QueryRow(ctx, `SELECT `+quickServicesSQL+` FROM customers c JOIN business_memberships m ON m.business_id=c.business_id AND m.id=$3
   WHERE c.business_id=$1 AND c.id=$2 AND c.deleted_at IS NULL AND `+customers.VisibleCustomerSQL, businessID, customerID, membershipID).Scan(&current)
		if err != nil {
			return 0, false, err
		}
		if !slices.Equal(input.Quick, current) {
			return 0, false, errNotPending
		}
		for i, id := range input.Services {
			if current[i].ID != id || current[i].Price != prices[id] {
				return 0, false, errNotPending
			}
		}
	}
	var visitID int64
	if err := tx.QueryRow(ctx, `INSERT INTO visits (business_id, customer_id, employee_membership_id, visited_at) VALUES ($1, $2, $3, $4::timestamptz) RETURNING id`, businessID, customerID, membershipID, endedAt).Scan(&visitID); err != nil {
		return 0, false, err
	}
	if err := insertVisitServices(ctx, tx, businessID, visitID, input.Services, prices); err != nil {
		return 0, false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM service_session_candidates WHERE business_id=$1 AND session_id=$2`, businessID, sessionID); err != nil {
		return 0, false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE service_sessions SET status = 'confirmed', reviewed_by_membership_id = $3, reviewed_at = now(), visit_id = $4, false_detection=false,
        suggestion_accepted = CASE WHEN match_reason='strong' THEN suggested_customer_id = $5 END
        WHERE business_id = $1 AND id = $2`, businessID, sessionID, membershipID, visitID, customerID); err != nil {
		return 0, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, err
	}
	customers.DiscardSessionFaces(businessID, sessionID)
	return visitID, faceSaved, nil
}

func (r repository) dismissSession(ctx context.Context, businessID, userID, sessionID int64, expectedRevision int, noService bool) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var membershipID int64
	err = tx.QueryRow(ctx, `SELECT id FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL FOR SHARE`, businessID, userID).Scan(&membershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotMember
	}
	if err != nil {
		return err
	}
	var status string
	var blocked bool
	var revision int
	err = tx.QueryRow(ctx, `SELECT status, revision, `+boundaryBlockedSQL+` FROM service_sessions ss WHERE business_id = $1 AND id = $2 AND assigned_membership_id = $3 FOR UPDATE`, businessID, sessionID, membershipID).Scan(&status, &revision, &blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if status != "pending" || blocked || expectedRevision != revision {
		return errNotPending
	}
	if _, err := tx.Exec(ctx, `DELETE FROM service_session_candidates WHERE business_id=$1 AND session_id=$2`, businessID, sessionID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE service_sessions SET status = 'dismissed', reviewed_by_membership_id = $3, reviewed_at = now(), false_detection = $4 WHERE business_id = $1 AND id = $2`, businessID, sessionID, membershipID, noService)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	customers.DiscardSessionFaces(businessID, sessionID)
	return nil
}
