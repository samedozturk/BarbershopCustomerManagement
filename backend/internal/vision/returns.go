package vision

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// An independent, unconfirmed interval wholly inside the break stays
// actionable. A confirmed service or overlap prevents an automatic merge.
// Used both when reserving the return and when committing the new segment.
const clearReturnGap = `NOT EXISTS (SELECT 1 FROM service_sessions n
    WHERE n.business_id=s.business_id AND n.source_assignment_id=s.source_assignment_id
      AND n.id<>s.id AND n.started_at>=s.ended_at
      AND (n.ended_at>$6 OR n.status NOT IN ('pending','dismissed')
           OR n.assigned_membership_id IS DISTINCT FROM s.assigned_membership_id
           OR n.return_hold_until>now() OR n.awaits_next OR n.previous_event_id IS NOT NULL))`

func (h handler) holdReturn(w http.ResponseWriter, r *http.Request, tx pgx.Tx, business int64, _ member) (result, error) {
	var input struct {
		Assignment  string     `json:"assignment_id"`
		Next        string     `json:"returning_event_id"`
		StartedAt   time.Time  `json:"started_at"`
		Intervening []string   `json:"intervening_events"`
		VerifiedAt  *time.Time `json:"verified_at"`
		Release     bool       `json:"release"`
	}
	event := r.PathValue("event")
	if decode(w, r, &input) != nil || !uuidPattern.MatchString(event) || !uuidPattern.MatchString(input.Assignment) ||
		!uuidPattern.MatchString(input.Next) || event == input.Next || (!input.Release && input.StartedAt.IsZero()) {
		return result{}, badInput
	}
	if len(input.Intervening) > 20 {
		return result{}, badInput
	}
	for _, id := range input.Intervening {
		if !uuidPattern.MatchString(id) || id == event || id == input.Next {
			return result{}, badInput
		}
	}
	ctx := r.Context()
	if err := lockSessionEvents(ctx, tx, business, input.Assignment); err != nil {
		return result{}, err
	}
	a, err := lockAssignment(ctx, tx, business, input.Assignment)
	if err != nil {
		return result{}, err
	}
	var parentID int64
	err = tx.QueryRow(ctx, `SELECT COALESCE(merged_into_session_id,id) FROM service_sessions
        WHERE business_id=$1 AND event_id=$2 AND source_assignment_id=$3 AND assigned_membership_id=$4`,
		business, event, input.Assignment, a.Membership.ID).Scan(&parentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, apiError{409, "return_unavailable"}
	}
	if err != nil {
		return result{}, err
	}
	if input.Release {
		_, err = tx.Exec(ctx, `UPDATE service_sessions SET returning_event_id=NULL,return_hold_until=NULL,returning_started_at=NULL
			WHERE business_id=$1 AND id=$2 AND source_assignment_id=$3 AND assigned_membership_id=$4
			AND returning_event_id=$5 AND status='pending'`, business, parentID, input.Assignment, a.Membership.ID, input.Next)
		return result{200, map[string]bool{"released": err == nil}}, err
	}
	var id int64
	err = tx.QueryRow(ctx, `UPDATE service_sessions s SET returning_event_id=$5,return_hold_until=now()+interval '120 seconds',returning_started_at=$6
		WHERE s.business_id=$1 AND s.id=$2 AND s.source_assignment_id=$3 AND s.assigned_membership_id=$4
		AND s.status='pending' AND NOT s.awaits_next AND s.previous_event_id IS NULL
		AND $6::timestamptz >= s.ended_at+interval '45 seconds' AND $6::timestamptz <= s.ended_at+interval '15 minutes'
		AND $6::timestamptz <= now()-interval '24 seconds'
		AND (((s.return_hold_until IS NULL OR s.return_hold_until<=now()) AND
             NOT EXISTS (SELECT 1 FROM service_sessions gap WHERE gap.business_id=s.business_id
                 AND gap.source_assignment_id=s.source_assignment_id AND gap.started_at>=s.ended_at
                 AND gap.status='pending' AND NOT (gap.event_id::text=ANY(coalesce($8::text[], '{}'))))
             AND (now() <= $6::timestamptz+interval '30 seconds'
              OR ($7::timestamptz >= $6 AND $7 BETWEEN now()-interval '10 seconds' AND now()+interval '5 seconds')))
		  OR (s.returning_event_id=$5 AND s.return_hold_until>now() AND s.returning_started_at IS NOT DISTINCT FROM $6))
		AND `+clearReturnGap+`
		RETURNING s.id`, business, parentID, input.Assignment, a.Membership.ID, input.Next, input.StartedAt, input.VerifiedAt, input.Intervening).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return result{}, apiError{409, "return_unavailable"}
	}
	return result{200, map[string]int64{"session_id": id}}, err
}
