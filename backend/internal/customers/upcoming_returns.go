package customers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) UpcomingReturns() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var result json.RawMessage
		err := h.db.QueryRow(r.Context(), `
			WITH member AS (
				SELECT id, business_id, role,
				       (statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date AS today
				FROM business_memberships
				WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL
			), upcoming AS (
				SELECT c.id, c.name, f.result->>'from' AS range_from, f.result->>'through' AS range_through,
				       GREATEST(m.today, COALESCE((f.result->>'estimated_date')::date, (f.result->>'from')::date)) - m.today AS days_until,
				       last_visit.visited_at AS last_visit_at
				FROM member m
				JOIN customers c ON c.business_id = m.business_id AND c.deleted_at IS NULL AND `+VisibleCustomerSQL+`
				JOIN customer_return_forecasts f ON f.business_id = c.business_id AND f.customer_id = c.id
				LEFT JOIN customer_forecast_revisions r ON r.business_id = c.business_id AND r.customer_id = c.id
				LEFT JOIN LATERAL (
					SELECT max(v.visited_at) AS visited_at FROM visits v
					WHERE v.business_id = c.business_id AND v.customer_id = c.id AND v.cancelled_at IS NULL
						AND v.visited_at <= statement_timestamp() AND (m.role = 'owner' OR v.employee_membership_id = m.id)
				) last_visit ON true
				WHERE f.revision = COALESCE(r.revision, 0) AND f.result->>'status' = 'available'
					AND (f.result->>'through')::date >= m.today AND (f.result->>'from')::date < m.today + 30
			), cards AS (
				SELECT id, days_until, jsonb_build_object('customer_id', id, 'name', name,
				       'from', range_from, 'through', range_through, 'last_visit_at', last_visit_at) AS card
				FROM upcoming WHERE days_until BETWEEN 0 AND 29
			)
			SELECT jsonb_build_object(
				'next_week', COALESCE(jsonb_agg(c.card ORDER BY c.days_until, c.id) FILTER (WHERE c.days_until < 7), '[]'::jsonb),
				'later_this_month', COALESCE(jsonb_agg(c.card ORDER BY c.days_until, c.id) FILTER (WHERE c.days_until >= 7), '[]'::jsonb)
			)
			FROM member m LEFT JOIN cards c ON true GROUP BY m.id`, businessID, userID).Scan(&result)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "business not found or membership required")
		case err != nil:
			slog.ErrorContext(r.Context(), "upcoming returns query failed", "business_id", businessID, "error", err)
			writeError(w, http.StatusInternalServerError, "could not list upcoming customer returns")
		default:
			writeJSON(w, http.StatusOK, result)
		}
	})
}
