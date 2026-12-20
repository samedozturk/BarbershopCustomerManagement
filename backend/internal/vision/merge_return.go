package vision

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Serialize event delivery and return holds for the same assignment.
func lockSessionEvents(ctx context.Context, tx pgx.Tx, business int64, assignmentID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::bigint::text || ':' || $2::uuid::text, 0))`,
		business, assignmentID)
	return err
}

func lockReturnParent(ctx context.Context, tx pgx.Tx, business, memberID int64, assignment, previous, event string, start time.Time, suggested *int64) (int64, error) {
	if previous == "" {
		return 0, nil
	}
	var parentID int64
	var valid bool
	err := tx.QueryRow(ctx, `SELECT s.id, (s.status='pending'
		AND s.return_hold_until>clock_timestamp() AND s.returning_started_at=$6
		AND ($7::bigint IS NULL OR s.suggested_customer_id IS NULL OR s.suggested_customer_id=$7)
		AND `+clearReturnGap+`) IS TRUE
		FROM service_sessions prior JOIN service_sessions s
			ON s.business_id=prior.business_id AND s.id=COALESCE(prior.merged_into_session_id,prior.id)
		WHERE prior.business_id=$1 AND prior.event_id=$2 AND s.source_assignment_id=$3
			AND s.assigned_membership_id=$4 AND s.returning_event_id=$5
		FOR UPDATE OF s`, business, previous, assignment, memberID, event, start, suggested).Scan(&parentID, &valid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !valid {
		_, err = tx.Exec(ctx, `UPDATE service_sessions SET returning_event_id=NULL,return_hold_until=NULL,returning_started_at=NULL
			WHERE business_id=$1 AND id=$2`, business, parentID)
		return 0, err
	}
	return parentID, nil
}

func mergeVerifiedReturn(ctx context.Context, tx pgx.Tx, business, parent, child int64, end time.Time) error {
	// Only reclassify unreviewed short intervals inside a verified break.
	// A restored card has a new revision and cannot be moved back by automation.
	if _, err := tx.Exec(ctx, `UPDATE service_sessions gap SET review_reason='break', revision=gap.revision+1
		FROM service_sessions p, service_sessions c
		WHERE p.business_id=$1 AND p.id=$2 AND c.business_id=$1 AND c.id=$3
		AND gap.business_id=$1 AND gap.source_assignment_id=p.source_assignment_id
		AND gap.assigned_membership_id=p.assigned_membership_id
		AND gap.started_at>=p.ended_at AND gap.ended_at<=c.started_at
		AND gap.status='pending' AND gap.revision=0 AND gap.review_reason IS NULL
		AND gap.service_score<=50 AND gap.ended_at-gap.started_at<=interval '4 minutes'
		AND gap.suggested_customer_id IS NULL AND gap.match_reason IN ('no_match','insufficient_samples')
		AND NOT EXISTS (SELECT 1 FROM service_session_candidates sc WHERE sc.business_id=$1 AND sc.session_id=gap.id)`,
		business, parent, child); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE service_sessions p SET review_reason=NULL, ended_at=$4, original_ended_at=COALESCE(p.original_ended_at,p.ended_at), revision=p.revision+1,
		suggested_customer_id=COALESCE(p.suggested_customer_id,c.suggested_customer_id),
		match_reason=CASE WHEN COALESCE(p.suggested_customer_id,c.suggested_customer_id) IS NOT NULL THEN 'strong'
			ELSE COALESCE(c.match_reason,p.match_reason) END,
		return_hold_until=NULL,returning_event_id=NULL,returning_started_at=NULL
		FROM service_sessions c WHERE p.business_id=$1 AND p.id=$2 AND c.business_id=$1 AND c.id=$3`, business, parent, child, end); err != nil {
		return err
	}
	var candidates []int64
	if err := tx.QueryRow(ctx, `SELECT ARRAY(
        SELECT customer_id FROM service_session_candidates
        WHERE business_id=$1 AND session_id IN ($2,$3)
          AND NOT EXISTS (SELECT 1 FROM service_sessions WHERE business_id=$1 AND id=$2 AND suggested_customer_id IS NOT NULL)
        GROUP BY customer_id
        ORDER BY min(rank + CASE WHEN session_id=$2 THEN 0 ELSE 3 END), customer_id LIMIT 3
    )`, business, parent, child).Scan(&candidates); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM service_session_candidates WHERE business_id=$1 AND session_id IN ($2,$3)`,
		business, parent, child); err != nil {
		return err
	}
	if len(candidates) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO service_session_candidates(business_id,session_id,customer_id,rank)
            SELECT $1,$2,customer_id,rank FROM unnest($3::bigint[]) WITH ORDINALITY AS c(customer_id,rank)`,
			business, parent, candidates); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE service_sessions SET status='merged',merged_into_session_id=$2
		WHERE business_id=$1 AND id=$3`, business, parent, child)
	return err
}
