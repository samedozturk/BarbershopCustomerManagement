package visits

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"barbershop/internal/customers"
	"github.com/jackc/pgx/v5"
)

const boundaryBlockedSQL = `ss.previous_event_id IS NOT NULL OR COALESCE(ss.return_hold_until>now(),false) OR
	(ss.awaits_next AND (ss.created_at>now()-interval '24 hours' OR EXISTS (
	SELECT 1 FROM service_sessions child WHERE child.business_id=ss.business_id AND child.previous_event_id=ss.event_id
	AND child.assigned_membership_id=ss.assigned_membership_id)))`

func (h *Handler) ResolveBoundary() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		business, user, ok := requestIDs(w, r)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("sessionID"), 10, 64)
		var input struct {
			Decision string `json:"decision"`
		}
		if err != nil || id < 1 || !decodeJSON(w, r, &input) || (input.Decision != "same" && input.Decision != "different") {
			writeError(w, 400, "invalid boundary decision")
			return
		}
		err = h.service.repo.resolveBoundary(r.Context(), business, user, id, input.Decision == "same")
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, 404, "session boundary not found")
		case errors.Is(err, errNotPending):
			writeError(w, 409, "session boundary is no longer available")
		case err != nil:
			slog.ErrorContext(r.Context(), "session boundary resolution failed", "error", err)
			writeError(w, 500, "could not resolve session boundary")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

func (r repository) resolveBoundary(ctx context.Context, business, user, id int64, same bool) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	var member int64
	if err = tx.QueryRow(ctx, `SELECT id FROM business_memberships WHERE business_id=$1 AND user_id=$2 AND removed_at IS NULL FOR SHARE`, business, user).Scan(&member); err != nil {
		return err
	}
	var parent int64
	var parentEvent, childEvent string
	err = tx.QueryRow(ctx, `SELECT p.id,p.event_id::text,c.event_id::text FROM service_sessions c JOIN service_sessions p
	ON p.business_id=c.business_id AND p.event_id=c.previous_event_id AND p.source_assignment_id=c.source_assignment_id
	WHERE c.business_id=$1 AND c.id=$2 AND c.assigned_membership_id=$3 AND p.assigned_membership_id=$3
	AND c.status='pending' AND p.status='pending' AND p.previous_event_id IS NULL
	AND p.awaits_next AND p.ended_at<=c.started_at`, business, id, member).Scan(&parent, &parentEvent, &childEvent)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM service_sessions WHERE business_id=$1 AND id IN ($2,$3) ORDER BY id FOR UPDATE`, business, id, parent)
	if err != nil {
		return err
	}
	if _, err = pgx.CollectRows(rows, pgx.RowTo[int64]); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE service_sessions SET previous_event_id=NULL WHERE business_id=$1 AND id=$2 AND status='pending' AND previous_event_id=$3`, business, id, parentEvent)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errNotPending
	}
	if same {
		_, err = tx.Exec(ctx, `UPDATE service_sessions p SET ended_at=c.ended_at, awaits_next=c.awaits_next, suggested_customer_id=NULL
		    FROM service_sessions c WHERE p.business_id=$1 AND c.business_id=$1 AND p.id=$2 AND c.id=$3`, business, parent, id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE service_sessions SET status='dismissed',reviewed_by_membership_id=$2,reviewed_at=now(),
		    merged_into_session_id=$4,awaits_next=false WHERE business_id=$1 AND id=$3`, business, member, id, parent)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE service_sessions SET previous_event_id=$2 WHERE business_id=$1 AND previous_event_id=$3`, business, parentEvent, childEvent)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM service_session_candidates WHERE business_id=$1 AND session_id IN ($2,$3)`, business, parent, id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE service_sessions SET awaits_next=false WHERE business_id=$1 AND id=$2`, business, parent)
	}
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	if same {
		customers.DiscardSessionFaces(business, parent)
		customers.DiscardSessionFaces(business, id)
	}
	return nil
}

// RestoreSession moves a flagged, still pending card to the ordinary inbox.
// It cannot reopen dismissed services or confirm a customer on the user's behalf.
func (h *Handler) RestoreSession() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		business, user, ok := requestIDs(w, r)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("sessionID"), 10, 64)
		revision, parseErr := strconv.Atoi(r.URL.Query().Get("session_revision"))
		if err != nil || id < 1 || parseErr != nil || revision < 0 {
			writeError(w, 400, "invalid session or revision")
			return
		}
		err = h.service.repo.db.QueryRow(r.Context(), `UPDATE service_sessions ss
			SET review_reason=NULL, revision=ss.revision+1
			FROM business_memberships m
			WHERE ss.business_id=$1 AND ss.id=$2 AND m.business_id=$1 AND m.user_id=$3
			AND m.removed_at IS NULL AND m.id=ss.assigned_membership_id
			AND ss.status='pending' AND ss.review_reason IS NOT NULL AND ss.revision=$4
			AND NOT (`+boundaryBlockedSQL+`) RETURNING ss.id`, business, id, user, revision).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 409, "session unavailable")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "session restore failed", "error", err)
			writeError(w, 500, "could not restore session")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
