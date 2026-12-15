package prediction

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"barbershop/internal/auth"
	"barbershop/internal/platform/database"

	"github.com/jackc/pgx/v5"
)

func Weekly(db *database.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json")
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
		week, valid := parseWeek(r.URL.Query().Get("week_start"))
		if err != nil || businessID < 1 || !valid {
			writeError(w, http.StatusBadRequest, "use a positive business id and a Monday week_start in YYYY-MM-DD format")
			return
		}

		var response json.RawMessage
		err = db.QueryRow(r.Context(), `
			SELECT jsonb_build_object(
				'week_start', to_char($3::date, 'YYYY-MM-DD'),
				'week_end', to_char($3::date + 7, 'YYYY-MM-DD'),
				'time_zone', 'Europe/Istanbul',
				'status', CASE WHEN f.week_start IS NULL THEN 'unavailable'
					WHEN f.finalized_at IS NULL THEN 'pending_close' ELSE 'finalized' END,
				'forecast', CASE WHEN f.week_start IS NOT NULL THEN jsonb_build_object(
					'visit_low', f.visit_low, 'visit_high', f.visit_high,
					'revenue_low_cents', f.revenue_low_cents, 'revenue_high_cents', f.revenue_high_cents) END,
				'actual', CASE WHEN f.finalized_at IS NOT NULL THEN jsonb_build_object(
					'visit_count', f.actual_visits, 'revenue_cents', f.actual_revenue_cents,
					'visits_vs_forecast', CASE WHEN f.actual_visits < f.visit_low THEN 'below'
						WHEN f.actual_visits > f.visit_high THEN 'above' ELSE 'within' END,
					'revenue_vs_forecast', CASE WHEN f.actual_revenue_cents < f.revenue_low_cents THEN 'below'
						WHEN f.actual_revenue_cents > f.revenue_high_cents THEN 'above' ELSE 'within' END) END
			)
			FROM business_memberships m
			LEFT JOIN weekly_forecasts f ON f.business_id = m.business_id AND f.week_start = $3::date
			WHERE m.business_id = $1 AND m.user_id = $2 AND m.role = 'owner' AND m.removed_at IS NULL`,
			businessID, userID, week).Scan(&response)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "business not found or owner access required")
		case err != nil:
			slog.ErrorContext(r.Context(), "weekly forecast read failed", "business_id", businessID, "week_start", week.Format(time.DateOnly))
			writeError(w, http.StatusInternalServerError, "could not read weekly forecast")
		default:
			_, _ = w.Write(response)
		}
	})
}

func parseWeek(value string) (time.Time, bool) {
	week, err := time.Parse(time.DateOnly, value)
	return week, err == nil && week.Year() > 0 && week.Weekday() == time.Monday &&
		week.AddDate(0, 0, 7).Year() <= 9999
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}
