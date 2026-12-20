package vision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"barbershop/internal/customers"
	"github.com/jackc/pgx/v5"
)

const modelVersion = "sface-2021dec-yunet-2023mar-v1"

func embedding(version string, values []float64) (string, bool) {
	if version != modelVersion || len(values) != 128 {
		return "", false
	}
	var norm float64
	parts := make([]string, len(values))
	for i, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		norm += v * v
		parts[i] = strconv.FormatFloat(v, 'g', -1, 64)
	}
	if math.Abs(math.Sqrt(norm)-1) > 0.01 {
		return "", false
	}
	return "[" + strings.Join(parts, ",") + "]", true
}

func (h handler) work(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, _ int64, _ member) (result, error) {
	ctx := r.Context()
	if _, err := tx.Exec(ctx, `UPDATE face_enrollment_jobs SET status='expired',error_code='expired',finished_at=now()
        WHERE status='pending' AND expires_at<=now()`); err != nil {
		return result{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM face_enrollment_jobs WHERE finished_at<now()-interval '24 hours'`); err != nil {
		return result{}, err
	}
	type camera struct {
		Business int64           `json:"business_id"`
		Key      string          `json:"camera_key"`
		ID       string          `json:"assignment_id"`
		URL      string          `json:"stream_url"`
		Panel    json.RawMessage `json:"panel,omitempty"`
	}
	type pending struct {
		Business   int64     `json:"business_id"`
		ID         string    `json:"id"`
		Assignment string    `json:"assignment_id"`
		Expires    time.Time `json:"expires_at"`
	}
	cameras, jobs := []camera{}, []pending{}
	details := "NULL::json"
	if r.URL.Query().Get("panel") == "1" {
		details = `(SELECT json_build_object('business',b.name,'email',u.email,'role',m.role,
            'latest',(SELECT json_build_object('id',s.id,'status',s.status)
                FROM service_sessions s WHERE s.business_id=c.business_id AND s.merged_into_session_id IS NULL
                AND s.assigned_membership_id=m.id AND s.source_assignment_id=c.assignment_id
                ORDER BY s.id DESC LIMIT 1))
            FROM businesses b JOIN users u ON u.id=m.user_id WHERE b.id=c.business_id)`
	}
	rows, err := tx.Query(ctx, `SELECT c.business_id,c.camera_key,c.assignment_id::text,c.stream_url,`+details+`
        FROM service_chairs c JOIN business_memberships m ON m.business_id=c.business_id AND m.id=c.membership_id
        WHERE c.stream_url IS NOT NULL AND m.removed_at IS NULL ORDER BY c.business_id,c.membership_id`)
	if err != nil {
		return result{}, err
	}
	for rows.Next() {
		var c camera
		if err := rows.Scan(&c.Business, &c.Key, &c.ID, &c.URL, &c.Panel); err != nil {
			rows.Close()
			return result{}, err
		}
		cameras = append(cameras, c)
	}
	if err = rows.Err(); err != nil {
		return result{}, err
	}
	rows, err = tx.Query(ctx, `SELECT j.business_id,j.id::text,j.assignment_id::text,j.expires_at FROM face_enrollment_jobs j
		JOIN service_chairs c ON c.assignment_id=j.assignment_id AND c.business_id=j.business_id
		JOIN business_memberships m ON m.business_id=c.business_id AND m.id=c.membership_id
		WHERE j.status='pending' AND j.expires_at>now() AND m.removed_at IS NULL
		AND c.stream_url IS NOT NULL ORDER BY j.created_at,j.id`)
	if err != nil {
		return result{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var j pending
		if err := rows.Scan(&j.Business, &j.ID, &j.Assignment, &j.Expires); err != nil {
			return result{}, err
		}
		jobs = append(jobs, j)
	}
	return result{200, map[string]any{"cameras": cameras, "jobs": jobs}}, rows.Err()
}

func (h handler) match(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	var input struct {
		Key        string    `json:"camera_key"`
		Assignment string    `json:"assignment_id"`
		Version    string    `json:"model_version"`
		Embedding  []float64 `json:"embedding"`
	}
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(input.Assignment) {
		return result{}, badInput
	}
	vector, valid := embedding(input.Version, input.Embedding)
	if !valid {
		return result{}, badInput
	}
	ctx := r.Context()
	a, err := lockAssignment(ctx, tx, business, input.Assignment)
	if err != nil {
		return result{}, err
	}
	if a.Key != input.Key {
		return result{}, changed
	}
	employee, err := employeeFaceMatch(ctx, tx, business, vector, input.Version)
	if err != nil {
		return result{}, err
	}
	if r.URL.Query().Get("employee_only") == "1" {
		return result{200, map[string]bool{"employee_match": employee}}, nil
	}
	if employee {
		return result{200, map[string]any{"employee_match": true, "suggested_customer_id": nil, "candidates": []any{}}}, nil
	}
	candidates, err := customers.ClosestFaces(ctx, tx, business, a.Membership.ID, a.Membership.Role, vector, input.Version)
	if err != nil {
		return result{}, err
	}
	var suggested *int64
	if len(candidates) > 0 && candidates[0].Distance <= 0.55 &&
		(len(candidates) == 1 || candidates[1].Distance-candidates[0].Distance >= 0.10) {
		suggested = &candidates[0].CustomerID
	}
	eligible := candidates[:0]
	for _, candidate := range candidates {
		if candidate.Distance <= 0.55 {
			eligible = append(eligible, candidate)
		}
	}
	response := map[string]any{"suggested_customer_id": suggested, "candidates": eligible}
	response["employee_match"] = false
	if r.URL.Query().Get("panel") == "1" && len(candidates) > 0 {
		response["distance"] = candidates[0].Distance
		if suggested != nil {
			var name string
			err = tx.QueryRow(ctx, `SELECT c.name FROM customers c JOIN business_memberships m
                ON m.business_id=c.business_id AND m.id=$3 AND m.removed_at IS NULL
                WHERE c.business_id=$1 AND c.id=$2 AND c.deleted_at IS NULL AND `+customers.VisibleCustomerSQL,
				business, *suggested, a.Membership.ID).Scan(&name)
			if err == nil {
				response["name"] = name
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return result{}, err
			}
		}
	}
	return result{200, response}, nil
}

func (h handler) session(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	var input struct {
		Event        string    `json:"event_id"`
		Key          string    `json:"camera_key"`
		Assignment   string    `json:"assignment_id"`
		Start        time.Time `json:"started_at"`
		End          time.Time `json:"ended_at"`
		Suggested    *int64    `json:"suggested_customer_id"`
		Candidates   []int64   `json:"candidate_customer_ids,omitempty"`
		Previous     string    `json:"previous_event_id,omitempty"`
		AwaitsNext   bool      `json:"awaits_next,omitempty"`
		MatchReason  string    `json:"match_reason,omitempty"`
		ServiceScore *int      `json:"service_score,omitempty"`
	}
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(input.Event) ||
		!uuidPattern.MatchString(input.Assignment) || input.Start.IsZero() || !input.Start.Before(input.End) ||
		input.End.After(time.Now().Add(5*time.Second)) || (input.Suggested != nil && *input.Suggested <= 0) {
		return result{}, badInput
	}
	if input.ServiceScore != nil && (*input.ServiceScore < 0 || *input.ServiceScore > 100) {
		return result{}, badInput
	}
	if input.Previous != "" && (!uuidPattern.MatchString(input.Previous) || input.Previous == input.Event) {
		return result{}, badInput
	}
	if len(input.Candidates) > 3 || (input.Suggested != nil && len(input.Candidates) != 0) {
		return result{}, badInput
	}
	switch input.MatchReason {
	case "", "strong", "ambiguous", "no_match", "insufficient_samples", "match_unavailable":
	default:
		return result{}, badInput
	}
	seen := make(map[int64]bool, len(input.Candidates))
	for _, id := range input.Candidates {
		if id <= 0 || seen[id] {
			return result{}, badInput
		}
		seen[id] = true
	}
	input.Start, input.End = input.Start.UTC(), input.End.UTC()
	body, _ := json.Marshal(input)
	hash := sha256.Sum256(body)
	digest := hex.EncodeToString(hash[:])
	ctx := r.Context()
	existing := func() (result, error) {
		var sessionID int64
		var previous string
		err := tx.QueryRow(ctx, `SELECT id,event_hash FROM service_sessions WHERE business_id=$1 AND event_id=$2`, business, input.Event).Scan(&sessionID, &previous)
		if err != nil {
			return result{}, err
		}
		if previous != digest {
			return result{}, apiError{409, "event_conflict"}
		}
		return result{200, map[string]int64{"session_id": sessionID}}, nil
	}
	if err := lockSessionEvents(ctx, tx, business, input.Assignment); err != nil {
		return result{}, err
	}
	previous, err := existing()
	if !errors.Is(err, pgx.ErrNoRows) {
		return previous, err
	}
	a, err := lockAssignment(ctx, tx, business, input.Assignment)
	if err != nil {
		return result{}, err
	}
	if a.Key != input.Key {
		return result{}, changed
	}
	observedSuggestion := input.Suggested
	if input.Suggested != nil {
		err = checkCustomer(ctx, tx, business, a.Membership, *input.Suggested)
		if errors.Is(err, notFound) {
			input.Suggested = nil
		} else if err != nil {
			return result{}, err
		}
	}
	parentID, err := lockReturnParent(ctx, tx, business, a.Membership.ID, input.Assignment, input.Previous, input.Event, input.Start, observedSuggestion)
	if err != nil {
		return result{}, err
	}
	// Never hide a short demo, recognized customer or linked return.
	reason := ""
	duration := input.End.Sub(input.Start)
	if input.ServiceScore != nil && *input.ServiceScore <= 25 && input.Previous == "" &&
		duration >= time.Minute && duration < 5*time.Minute && observedSuggestion == nil &&
		len(input.Candidates) == 0 && (input.MatchReason == "no_match" || input.MatchReason == "insufficient_samples") {
		reason = "standing"
	}
	var sessionID int64
	err = tx.QueryRow(ctx, `INSERT INTO service_sessions(business_id,assigned_membership_id,started_at,ended_at,suggested_customer_id,event_id,source_assignment_id,event_hash,match_reason,service_score,review_reason)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,NULLIF($11,'')) ON CONFLICT(business_id,event_id) DO NOTHING RETURNING id`,
		business, a.Membership.ID, input.Start, input.End, input.Suggested, input.Event, input.Assignment, digest, input.MatchReason, input.ServiceScore, reason).Scan(&sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return existing()
	}
	if err != nil {
		return result{}, err
	}
	for i, candidate := range input.Candidates {
		err = checkCustomer(ctx, tx, business, a.Membership, candidate)
		if errors.Is(err, notFound) {
			continue
		}
		if err != nil {
			return result{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO service_session_candidates(business_id,session_id,customer_id,rank)
            VALUES($1,$2,$3,$4)`, business, sessionID, candidate, i+1); err != nil {
			return result{}, err
		}
	}
	if parentID == 0 && input.Previous == "" && input.MatchReason == "strong" && input.Suggested != nil {
		merged, err := mergeStrongReturns(ctx, tx, business, a, *input.Suggested, sessionID)
		if err != nil {
			return result{}, err
		}
		if merged {
			return result{201, map[string]int64{"session_id": sessionID}}, nil
		}
	}
	notifyID := sessionID
	if parentID != 0 {
		var previouslyFlagged bool
		if err := tx.QueryRow(ctx, `SELECT review_reason IS NOT NULL FROM service_sessions WHERE business_id=$1 AND id=$2`,
			business, parentID).Scan(&previouslyFlagged); err != nil {
			return result{}, err
		}
		if err := mergeVerifiedReturn(ctx, tx, business, parentID, sessionID, input.End); err != nil {
			return result{}, err
		}
		if !previouslyFlagged {
			return result{201, map[string]int64{"session_id": sessionID}}, nil
		}
		notifyID = parentID
	}
	if reason != "" {
		return result{201, map[string]int64{"session_id": sessionID}}, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO push_outbox (business_id, session_id, membership_id, token)
        SELECT $1,$2,m.id,t.token
        FROM business_memberships m JOIN push_tokens t ON t.user_id=m.user_id
        WHERE m.business_id=$1 AND m.id=$3 AND m.removed_at IS NULL
        ON CONFLICT DO NOTHING`, business, notifyID, a.Membership.ID); err != nil {
		return result{}, err
	}
	return result{201, map[string]int64{"session_id": sessionID}}, nil
}
