package visits

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"barbershop/internal/customers"
)

// Dismiss only the exact revisions selected by the assigned barber.
// A return hold or a concurrent restore invalidates the entire selection.
func (h *Handler) DismissBatch() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		business, user, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var input struct {
			Sessions []struct {
				ID       int64  `json:"session_id"`
				Revision *int64 `json:"session_revision"`
			} `json:"sessions"`
		}
		if !decodeJSON(w, r, &input) || len(input.Sessions) < 1 || len(input.Sessions) > 100 {
			writeError(w, 400, "select 1 to 100 sessions")
			return
		}
		seen := make(map[int64]bool)
		var ids, revisions []int64
		for _, item := range input.Sessions {
			if item.ID < 1 || seen[item.ID] || item.Revision == nil || *item.Revision < 0 {
				writeError(w, 400, "invalid session selection")
				return
			}
			seen[item.ID] = true
			ids = append(ids, item.ID)
			revisions = append(revisions, *item.Revision)
		}
		err := h.service.repo.dismissBatch(r.Context(), business, user, ids, revisions)
		switch {
		case errors.Is(err, errNotPending):
			writeError(w, 409, "session selection changed")
		case err != nil:
			slog.ErrorContext(r.Context(), "batch dismissal failed", "error", err)
			writeError(w, 500, "could not dismiss sessions")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

func (r repository) dismissBatch(ctx context.Context, business, user int64, ids, revisions []int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	result, err := tx.Exec(ctx, `WITH selected AS MATERIALIZED (
        SELECT ss.id, m.id AS member FROM service_sessions ss
        JOIN business_memberships m ON m.business_id=ss.business_id AND m.id=ss.assigned_membership_id
        JOIN unnest($3::bigint[], $4::bigint[]) AS wanted(id,revision)
          ON wanted.id=ss.id AND wanted.revision=ss.revision
        WHERE ss.business_id=$1 AND m.user_id=$2 AND m.removed_at IS NULL
          AND ss.status='pending' AND ss.review_reason IS NOT NULL AND NOT (`+boundaryBlockedSQL+`)
        ORDER BY ss.id FOR UPDATE OF ss FOR SHARE OF m
    )
    UPDATE service_sessions s SET status='dismissed', reviewed_at=now(),
        reviewed_by_membership_id=selected.member, false_detection=true
    FROM selected WHERE s.business_id=$1 AND s.id=selected.id`, business, user, ids, revisions)
	if err != nil {
		return err
	}
	if result.RowsAffected() != int64(len(ids)) {
		return errNotPending
	}
	if _, err = tx.Exec(ctx, `DELETE FROM service_session_candidates WHERE business_id=$1 AND session_id=ANY($2::bigint[])`, business, ids); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	for _, id := range ids {
		customers.DiscardSessionFaces(business, id)
	}
	return nil
}
