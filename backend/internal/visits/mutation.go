package visits

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type visitCorrection struct {
	CustomerID *int64     `json:"customer_id"`
	VisitedAt  *time.Time `json:"visited_at"`
	ServiceIDs []int64    `json:"service_ids"`
}

func (h *Handler) ChangeVisit() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		visitID, err := strconv.ParseInt(r.PathValue("visitID"), 10, 64)
		if err != nil || visitID < 1 {
			writeError(w, http.StatusBadRequest, "invalid visit id")
			return
		}
		var correction *visitCorrection
		if r.Method == http.MethodPatch {
			correction = new(visitCorrection)
			if !decodeJSON(w, r, correction) || !correction.valid() {
				writeError(w, http.StatusBadRequest, "provide a valid customer, visit date or service list")
				return
			}
		}

		err = h.service.repo.changeVisit(r.Context(), businessID, userID, visitID, correction)
		switch {
		case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errNotFound):
			writeError(w, http.StatusNotFound, "visit, customer or active service not found")
		case err != nil:
			slog.ErrorContext(r.Context(), "visit change failed", "visit_id", visitID)
			writeError(w, http.StatusInternalServerError, "could not change visit")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

func (c visitCorrection) valid() bool {
	return (c.CustomerID != nil || c.VisitedAt != nil || c.ServiceIDs != nil) &&
		(c.CustomerID == nil || *c.CustomerID > 0) &&
		(c.VisitedAt == nil || (!c.VisitedAt.IsZero() && !c.VisitedAt.After(time.Now()))) &&
		(c.ServiceIDs == nil || validateServiceIDs(c.ServiceIDs) == nil)
}

func (r repository) changeVisit(ctx context.Context, businessID, userID, visitID int64, correction *visitCorrection) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var memberID int64
	var role string
	if err := tx.QueryRow(ctx, `SELECT id, role FROM business_memberships
		WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL FOR SHARE`,
		businessID, userID).Scan(&memberID, &role); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT id FROM visits WHERE business_id = $1 AND id = $2
		AND cancelled_at IS NULL AND ($3 = 'owner' OR employee_membership_id = $4) FOR UPDATE`,
		businessID, visitID, role, memberID).Scan(&visitID); err != nil {
		return err
	}
	if correction == nil {
		_, err = tx.Exec(ctx, `UPDATE visits SET cancelled_at = now() WHERE business_id = $1 AND id = $2`, businessID, visitID)
	} else {
		if correction.CustomerID != nil {
			if _, err := resolveCustomer(ctx, tx, businessID, memberID, role, confirmInput{CustomerID: correction.CustomerID}); err != nil {
				return err
			}
		}
		if correction.ServiceIDs != nil {
			if err := replaceVisitServices(ctx, tx, businessID, visitID, correction.ServiceIDs); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE visits SET customer_id = COALESCE($3, customer_id),
			visited_at = COALESCE($4, visited_at) WHERE business_id = $1 AND id = $2`,
			businessID, visitID, correction.CustomerID, correction.VisitedAt)
	}
	if err != nil {
		return err
	}
	if correction == nil || correction.CustomerID != nil {
		if _, err := tx.Exec(ctx, `UPDATE face_embeddings f SET revoked_at=now()
            FROM service_sessions s JOIN visits v ON v.business_id=s.business_id AND v.id=s.visit_id
            WHERE s.business_id=$1 AND v.id=$2 AND f.business_id=s.business_id AND f.source_session_id=s.id
            AND f.revoked_at IS NULL AND (v.cancelled_at IS NOT NULL OR f.customer_id<>v.customer_id)`, businessID, visitID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM visit_return_ratings r USING visits v
			WHERE r.business_id = $1 AND r.visit_id = $2 AND v.business_id = r.business_id
				AND v.id = r.visit_id AND (v.cancelled_at IS NOT NULL OR v.customer_id <> r.customer_id)`,
			businessID, visitID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func replaceVisitServices(ctx context.Context, tx pgx.Tx, businessID, visitID int64, ids []int64) error {
	rows, err := tx.Query(ctx, `SELECT service_id FROM visit_services WHERE business_id = $1 AND visit_id = $2`, businessID, visitID)
	if err != nil {
		return err
	}
	existing, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	var added []int64
	for _, id := range ids {
		if !slices.Contains(existing, id) {
			added = append(added, id)
		}
	}
	if len(added) > 0 {
		prices, err := activeServicePrices(ctx, tx, businessID, added)
		if err != nil {
			return err
		}
		if err := insertVisitServices(ctx, tx, businessID, visitID, added, prices); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `DELETE FROM visit_services WHERE business_id = $1 AND visit_id = $2
		AND service_id <> ALL($3::bigint[])`, businessID, visitID, ids)
	return err
}
