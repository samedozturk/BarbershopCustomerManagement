package customers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
)

type segmentCounts struct {
	Frequent     int64 `json:"frequent"`
	Regular      int64 `json:"regular"`
	AtRisk       int64 `json:"at_risk"`
	Lost         int64 `json:"lost"`
	Insufficient int64 `json:"insufficient"`
}

func (h *Handler) SegmentCounts() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var counts segmentCounts
		err := h.db.QueryRow(r.Context(), `
			SELECT count(c.id) FILTER (WHERE s.segment = 'frequent'),
				count(c.id) FILTER (WHERE s.segment = 'regular'),
				count(c.id) FILTER (WHERE s.segment = 'at_risk'),
				count(c.id) FILTER (WHERE s.segment = 'lost'),
				count(c.id) FILTER (WHERE s.segment = 'insufficient')
			FROM business_memberships m
			LEFT JOIN customers c ON c.business_id = m.business_id AND c.deleted_at IS NULL AND `+VisibleCustomerSQL+`
			`+segmentSQL+`
			WHERE m.business_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL
			GROUP BY m.id`, businessID, userID).
			Scan(&counts.Frequent, &counts.Regular, &counts.AtRisk, &counts.Lost, &counts.Insufficient)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "customer segment counts failed", "business_id", businessID, "error", err)
			writeError(w, http.StatusInternalServerError, "could not count customer segments")
			return
		}
		writeJSON(w, http.StatusOK, counts)
	})
}
