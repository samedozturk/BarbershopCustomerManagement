package visits

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type revenueSummary struct {
	VisitCount  int64  `json:"visit_count"`
	TotalAmount string `json:"total_amount"`
}

func (h *Handler) RevenueSummary() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}

		query := r.URL.Query()
		from, fromErr := time.Parse(time.RFC3339, query.Get("from"))
		to, toErr := time.Parse(time.RFC3339, query.Get("to"))
		if fromErr != nil || toErr != nil || !from.Before(to) {
			writeError(w, http.StatusBadRequest, "from and to must be RFC3339 timestamps, with from before to")
			return
		}

		summary, err := h.service.repo.revenue(r.Context(), businessID, userID, from, to)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "business not found or membership required")
		case err != nil:
			slog.ErrorContext(r.Context(), "revenue summary failed", "business_id", businessID)
			writeError(w, http.StatusInternalServerError, "could not calculate revenue summary")
		default:
			writeJSON(w, http.StatusOK, summary)
		}
	})
}

func (r repository) revenue(ctx context.Context, businessID, userID int64, from, to time.Time) (revenueSummary, error) {
	var summary revenueSummary
	err := r.db.QueryRow(ctx, `
		SELECT count(DISTINCT v.id), COALESCE(sum(vs.price), 0.00)::text
		FROM business_memberships bm
		LEFT JOIN visits v ON v.business_id = bm.business_id
			AND (bm.role = 'owner' OR v.employee_membership_id = bm.id)
			AND v.cancelled_at IS NULL AND v.visited_at >= $3 AND v.visited_at < $4
		LEFT JOIN visit_services vs ON vs.business_id = v.business_id AND vs.visit_id = v.id
		WHERE bm.business_id = $1 AND bm.user_id = $2 AND bm.removed_at IS NULL
		GROUP BY bm.id`, businessID, userID, from, to).Scan(&summary.VisitCount, &summary.TotalAmount)
	return summary, err
}
