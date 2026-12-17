package customers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) ReturnCandidates() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		horizon := r.URL.Query().Get("horizon")
		if horizon == "" {
			horizon = "30"
		}
		limit := 20
		var err error
		if raw := r.URL.Query().Get("limit"); raw != "" {
			limit, err = strconv.Atoi(raw)
		}
		if err != nil || limit < 1 || limit > 50 || (horizon != "30" && horizon != "60" && horizon != "120") {
			writeError(w, http.StatusBadRequest, "horizon must be 30, 60 or 120 and limit must be between 1 and 50")
			return
		}
		var items json.RawMessage
		err = h.db.QueryRow(r.Context(), `
			WITH member AS (
				SELECT business_id, id, role FROM business_memberships
				WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL
			), candidates AS (
				SELECT c.business_id, c.id, c.name, c.phone, f.generated_at, f.result,
					(f.result->'probabilities'->>$3::text)::numeric AS probability
				FROM member m
				JOIN customers c ON c.business_id = m.business_id AND c.deleted_at IS NULL
				JOIN customer_return_forecasts f ON f.business_id = c.business_id AND f.customer_id = c.id
				LEFT JOIN customer_forecast_revisions r ON r.business_id = c.business_id AND r.customer_id = c.id
				WHERE f.revision = COALESCE(r.revision, 0) AND f.result->>'status' = 'available'
					AND (f.result->>'through')::date >= (statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date
					AND jsonb_typeof(f.result->'probabilities'->$3::text) = 'number'
					AND `+VisibleCustomerSQL+`
				ORDER BY probability DESC, c.id
				LIMIT $4
			)
			SELECT COALESCE((
				SELECT jsonb_agg(jsonb_build_object(
					'customer_id', c.id, 'name', c.name, 'phone', c.phone, 'segment', s.segment,
					'status', c.result->>'status', 'probabilities', c.result->'probabilities',
					'estimated_date', c.result->'estimated_date', 'from', c.result->'from',
					'through', c.result->'through', 'generated_at', c.generated_at
				) ORDER BY c.probability DESC, c.id)
				FROM candidates c
				`+segmentSQL+`
			), '[]'::jsonb)
			FROM member m`, businessID, userID, horizon, limit).Scan(&items)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "business not found or membership required")
		case err != nil:
			slog.ErrorContext(r.Context(), "return candidate search failed", "business_id", businessID, "error", err)
			writeError(w, http.StatusInternalServerError, "could not list return candidates")
		default:
			writeJSON(w, http.StatusOK, items)
		}
	})
}
