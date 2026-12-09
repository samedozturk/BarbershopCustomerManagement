package visits

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) RateReturn() http.Handler {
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
		var input struct {
			Likelihood string `json:"likelihood"`
		}
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid return rating")
			return
		}
		switch input.Likelihood {
		case "low", "medium", "high", "unsure":
		default:
			writeError(w, http.StatusBadRequest, "invalid return rating")
			return
		}

		err = h.service.repo.db.QueryRow(r.Context(), `
			WITH member AS (
				SELECT id FROM business_memberships
				WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL FOR SHARE
			), visit AS (
				SELECT v.id, v.customer_id FROM visits v JOIN member m ON m.id = v.employee_membership_id
				WHERE v.business_id = $1 AND v.id = $3 AND v.cancelled_at IS NULL FOR SHARE OF v
			)
			INSERT INTO visit_return_ratings (business_id, visit_id, customer_id, likelihood)
			SELECT $1, v.id, c.id, $4 FROM visit v JOIN customers c ON c.id = v.customer_id
			WHERE c.business_id = $1 AND c.deleted_at IS NULL FOR SHARE OF c
			ON CONFLICT (business_id, visit_id) DO UPDATE SET
				rated_at = CASE WHEN visit_return_ratings.likelihood = EXCLUDED.likelihood
					THEN visit_return_ratings.rated_at ELSE EXCLUDED.rated_at END,
				likelihood = EXCLUDED.likelihood
			RETURNING visit_id`, businessID, userID, visitID, input.Likelihood).Scan(&visitID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "visit not found or access required")
		case err != nil:
			slog.ErrorContext(r.Context(), "visit return rating failed", "business_id", businessID, "visit_id", visitID)
			writeError(w, http.StatusInternalServerError, "could not save return rating")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}
