package vision

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"barbershop/internal/customers"

	"github.com/jackc/pgx/v5"
)

func (h handler) samples(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	session, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || session < 1 {
		return result{}, badInput
	}
	var input struct {
		Event      string      `json:"event_id"`
		Assignment string      `json:"assignment_id"`
		Version    string      `json:"model_version"`
		Embeddings [][]float64 `json:"embeddings"`
	}
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(input.Event) || !uuidPattern.MatchString(input.Assignment) ||
		len(input.Embeddings) < 3 || len(input.Embeddings) > 5 {
		return result{}, badInput
	}
	vectors := make([]string, 0, len(input.Embeddings))
	for _, sample := range input.Embeddings {
		vector, ok := embedding(input.Version, sample)
		if !ok {
			return result{}, badInput
		}
		vectors = append(vectors, vector)
	}
	var end time.Time
	var targetID int64
	err = tx.QueryRow(r.Context(), `SELECT COALESCE(s.original_ended_at,s.ended_at),target.id FROM service_sessions s
        JOIN service_sessions target ON target.business_id=s.business_id AND target.id=COALESCE(s.merged_into_session_id,s.id)
        JOIN service_chairs c
		ON c.business_id=s.business_id AND c.assignment_id=s.source_assignment_id AND c.membership_id=s.assigned_membership_id
		JOIN business_memberships m ON m.business_id=c.business_id AND m.id=c.membership_id AND m.removed_at IS NULL
		WHERE s.business_id=$1 AND s.id=$2 AND s.event_id=$3 AND s.source_assignment_id=$4 AND target.status='pending'
		FOR UPDATE OF target`, business, session, input.Event, input.Assignment).Scan(&end, &targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, notFound
	}
	if err != nil {
		return result{}, err
	}
	customers.KeepSessionFaces(business, targetID, input.Version, vectors, end.Add(15*time.Minute))
	return result{200, map[string]bool{"accepted": true}}, nil
}

func (h handler) releaseBoundary(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	var input struct {
		Assignment string `json:"assignment_id"`
	}
	event := r.PathValue("event")
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(event) || !uuidPattern.MatchString(input.Assignment) {
		return result{}, badInput
	}
	a, err := lockAssignment(r.Context(), tx, business, input.Assignment)
	if err != nil {
		return result{}, err
	}
	_, err = tx.Exec(r.Context(), `UPDATE service_sessions s SET awaits_next=false
		WHERE s.business_id=$1 AND s.event_id=$2 AND s.source_assignment_id=$3 AND s.assigned_membership_id=$4
		AND s.status='pending' AND NOT EXISTS (SELECT 1 FROM service_sessions child
			WHERE child.business_id=s.business_id AND child.previous_event_id=s.event_id)`, business, event, input.Assignment, a.Membership.ID)
	return result{200, map[string]bool{"released": err == nil}}, err
}
