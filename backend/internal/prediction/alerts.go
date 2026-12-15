package prediction

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"barbershop/internal/auth"
	"barbershop/internal/platform/database"

	"github.com/jackc/pgx/v5"
)

func WeeklyAlerts(db *database.DB) http.Handler {
	return readResult(db, "weekly alerts", `
		SELECT jsonb_build_object(
			'unseen_count', count(*) FILTER (WHERE a.week_start IS NOT NULL AND r.seen_at IS NULL),
			'items', COALESCE(jsonb_agg(jsonb_build_object(
				'week_start', a.week_start,
				'visits_below_expected', a.visits_below_expected,
				'visits_above_expected', a.visits_above_expected,
				'revenue_below_expected', a.revenue_below_expected,
				'revenue_above_expected', a.revenue_above_expected,
				'forecast', jsonb_build_object(
					'visit_low', f.visit_low, 'visit_high', f.visit_high,
					'revenue_low_cents', f.revenue_low_cents, 'revenue_high_cents', f.revenue_high_cents),
				'actual', jsonb_build_object('visit_count', f.actual_visits, 'revenue_cents', f.actual_revenue_cents),
				'notified_at', r.notified_at, 'seen_at', r.seen_at, 'seen', r.seen_at IS NOT NULL
			) ORDER BY a.week_start DESC) FILTER (
				WHERE a.week_start IS NOT NULL AND (NOT $3::boolean OR r.seen_at IS NULL)
			), '[]'::jsonb)
		)
		FROM business_memberships m
		LEFT JOIN weekly_forecast_alerts a ON a.business_id = m.business_id
		LEFT JOIN weekly_forecasts f ON f.business_id = a.business_id AND f.week_start = a.week_start
		LEFT JOIN weekly_forecast_alert_receipts r ON r.business_id = a.business_id
			AND r.week_start = a.week_start AND r.membership_id = m.id
		WHERE m.business_id = $1 AND m.user_id = $2 AND m.role = 'owner' AND m.removed_at IS NULL
		GROUP BY m.id`, func(r *http.Request) ([]any, bool) {
		unseen := r.URL.Query().Get("unseen")
		return []any{unseen == "true"}, unseen == "" || unseen == "true" || unseen == "false"
	})
}

func MarkWeeklyAlertSeen(db *database.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json")
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
		week, valid := parseWeek(r.PathValue("weekStart"))
		if err != nil || businessID < 1 || !valid {
			writeError(w, http.StatusBadRequest, "use a positive business id and a Monday weekStart in YYYY-MM-DD format")
			return
		}
		var membershipID int64
		err = db.QueryRow(r.Context(), `
			WITH owner AS (
				SELECT id FROM business_memberships
				WHERE business_id = $1 AND user_id = $2 AND role = 'owner' AND removed_at IS NULL
				FOR SHARE
			)
			INSERT INTO weekly_forecast_alert_receipts AS receipt (business_id, week_start, membership_id, notified_at, seen_at)
			SELECT a.business_id, a.week_start, owner.id, now(), now()
			FROM owner JOIN weekly_forecast_alerts a ON a.business_id = $1 AND a.week_start = $3
			ON CONFLICT (business_id, week_start, membership_id) DO UPDATE
			SET notified_at = COALESCE(receipt.notified_at, EXCLUDED.notified_at),
				seen_at = COALESCE(receipt.seen_at, EXCLUDED.seen_at)
			RETURNING membership_id`, businessID, userID, week).Scan(&membershipID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "alert not found or owner access required")
		case err != nil:
			slog.ErrorContext(r.Context(), "weekly alert update failed", "business_id", businessID, "error", err)
			writeError(w, http.StatusInternalServerError, "could not mark alert seen")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}
