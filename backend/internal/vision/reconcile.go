package vision

import (
	"context"
	"errors"
	"time"

	"barbershop/internal/platform/database"

	"github.com/jackc/pgx/v5"
)

// Caller holds the assignment event lock and has checked customer visibility.
// Without live return proof, even a dismissed interval in the gap blocks a merge.
func mergeStrongReturns(ctx context.Context, tx pgx.Tx, business int64, a assignment, customer, incoming int64) (bool, error) {
	absorbed := false
	for {
		var parent, child int64
		var end time.Time
		err := tx.QueryRow(ctx, `SELECT p.id,c.id,c.ended_at
			FROM service_sessions p JOIN service_sessions c
			ON c.business_id=p.business_id AND c.source_assignment_id=p.source_assignment_id
			AND c.assigned_membership_id=p.assigned_membership_id AND c.suggested_customer_id=p.suggested_customer_id
			AND c.started_at BETWEEN p.ended_at+interval '45 seconds' AND p.ended_at+interval '15 minutes'
			WHERE p.business_id=$1 AND p.source_assignment_id=$2 AND p.assigned_membership_id=$3
			AND p.suggested_customer_id=$4 AND p.match_reason='strong' AND c.match_reason='strong'
			AND p.status='pending' AND c.status='pending' AND c.original_ended_at IS NULL
			AND p.review_reason IS NULL AND c.review_reason IS NULL
			AND NOT p.awaits_next AND NOT c.awaits_next AND p.previous_event_id IS NULL AND c.previous_event_id IS NULL
			AND (p.return_hold_until IS NULL OR p.return_hold_until<=now())
			AND (c.return_hold_until IS NULL OR c.return_hold_until<=now())
			AND NOT EXISTS (SELECT 1 FROM service_sessions other
			    WHERE other.business_id=p.business_id AND other.source_assignment_id=p.source_assignment_id
			    AND other.id NOT IN (p.id,c.id) AND other.merged_into_session_id IS DISTINCT FROM p.id
			    AND other.started_at<c.ended_at AND other.ended_at>p.started_at)
			ORDER BY p.started_at,c.started_at LIMIT 1 FOR UPDATE OF p,c`, business, a.ID, a.Membership.ID, customer).Scan(&parent, &child, &end)
		if errors.Is(err, pgx.ErrNoRows) {
			return absorbed, nil
		}
		if err != nil {
			return false, err
		}
		if err = mergeVerifiedReturn(ctx, tx, business, parent, child, end); err != nil {
			return false, err
		}
		absorbed = absorbed || child == incoming
	}
}

// ReconcilePending checks existing cards once on startup. Revalidate each group
// inside its own transaction before modifying any session.
func ReconcilePending(ctx context.Context, db *database.DB) error {
	rows, err := db.Query(ctx, `SELECT business_id, source_assignment_id::text, suggested_customer_id
		FROM service_sessions WHERE status='pending' AND match_reason='strong'
		AND source_assignment_id IS NOT NULL AND suggested_customer_id IS NOT NULL AND review_reason IS NULL
		GROUP BY business_id,source_assignment_id,suggested_customer_id HAVING count(*)>1`)
	if err != nil {
		return err
	}
	type group struct {
		Business   int64
		Assignment string
		Customer   int64
	}
	groups, err := pgx.CollectRows(rows, pgx.RowToStructByPos[group])
	if err != nil {
		return err
	}
	for _, g := range groups {
		err = pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			if err := lockSessionEvents(ctx, tx, g.Business, g.Assignment); err != nil {
				return err
			}
			a, err := lockAssignment(ctx, tx, g.Business, g.Assignment)
			if errors.Is(err, changed) {
				return nil
			}
			if err != nil {
				return err
			}
			err = checkCustomer(ctx, tx, g.Business, a.Membership, g.Customer)
			if errors.Is(err, notFound) {
				return nil
			}
			if err != nil {
				return err
			}
			_, err = mergeStrongReturns(ctx, tx, g.Business, a, g.Customer, 0)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}
