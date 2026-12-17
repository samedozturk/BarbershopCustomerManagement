package prediction

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"barbershop/internal/auth"
	"barbershop/internal/customers"
	"barbershop/internal/platform/database"

	"github.com/jackc/pgx/v5"
)

func Business(db *database.DB) http.Handler {
	return readResult(db, "business", `
		SELECT jsonb_build_object('start_date', to_char($3::date, 'YYYY-MM-DD'), 'days', $4::integer,
			'end_date', to_char($3::date + $4::integer, 'YYYY-MM-DD'), 'time_zone', 'Europe/Istanbul',
			'status', CASE WHEN f.result IS NULL THEN 'unavailable' ELSE 'available' END,
			'forecast', CASE WHEN f.result ? 'employee_revenue'
				THEN jsonb_set(f.result, '{employee_revenue}', employees.items) ELSE f.result END,
			'generated_at', f.generated_at)
		FROM business_memberships m
		LEFT JOIN business_forecasts f ON f.business_id = m.business_id AND f.start_date = $3 AND f.days = $4
		LEFT JOIN LATERAL (
			SELECT COALESCE(jsonb_agg(e.item || jsonb_build_object('email', u.email)
				ORDER BY e.position), '[]'::jsonb) AS items
			FROM jsonb_array_elements(f.result->'employee_revenue') WITH ORDINALITY AS e(item, position)
			LEFT JOIN business_memberships em ON em.business_id = m.business_id
				AND em.id = (e.item->>'membership_id')::bigint
			LEFT JOIN users u ON u.id = em.user_id AND u.deleted_at IS NULL
		) employees ON true
		WHERE m.business_id = $1 AND m.user_id = $2 AND m.role = 'owner' AND m.removed_at IS NULL`,
		func(r *http.Request) ([]any, bool) {
			start, ok := queryDate(r, "start_date")
			days, err := strconv.Atoi(r.URL.Query().Get("days"))
			return []any{start, days}, ok && err == nil && (days == 1 || days == 30) &&
				start.AddDate(0, 0, days).Year() <= 9999
		})
}

func Intraday(db *database.DB) http.Handler {
	return readResult(db, "intraday", `
		SELECT jsonb_build_object('date', to_char($3::date, 'YYYY-MM-DD'), 'time_zone', 'Europe/Istanbul',
			'status', CASE WHEN f.result IS NULL THEN 'unavailable' ELSE 'available' END,
			'forecast', f.result, 'generated_at', f.generated_at)
		FROM business_memberships m
		LEFT JOIN intraday_forecasts f ON f.business_id = m.business_id AND f.target_date = $3
		WHERE m.business_id = $1 AND m.user_id = $2 AND m.role = 'owner' AND m.removed_at IS NULL`,
		func(r *http.Request) ([]any, bool) {
			day, ok := queryDate(r, "date")
			return []any{day}, ok
		})
}

func CustomerReturn(db *database.DB) http.Handler {
	return readResult(db, "customer return", `
		SELECT jsonb_build_object('customer_id', c.id, 'time_zone', 'Europe/Istanbul',
			'status', COALESCE(f.result->>'status', 'unavailable'),
			'forecast', CASE WHEN f.result->>'status' = 'available' THEN f.result - 'status' END,
			'generated_at', f.generated_at)
		FROM business_memberships m
		JOIN customers c ON c.business_id = m.business_id AND c.id = $3 AND c.deleted_at IS NULL
		LEFT JOIN customer_forecast_revisions rev ON rev.business_id = c.business_id AND rev.customer_id = c.id
		LEFT JOIN customer_return_forecasts f ON f.business_id = c.business_id AND f.customer_id = c.id
			AND f.revision = COALESCE(rev.revision, 0)
			AND (f.result->>'status' <> 'available' OR
				(f.result->>'through')::date >= (now() AT TIME ZONE 'Europe/Istanbul')::date)
		WHERE m.business_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL AND `+customers.VisibleCustomerSQL,
		func(r *http.Request) ([]any, bool) {
			customerID, err := strconv.ParseInt(r.PathValue("customerID"), 10, 64)
			return []any{customerID}, err == nil && customerID > 0
		})
}

func queryDate(r *http.Request, name string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, r.URL.Query().Get(name))
	return d, err == nil && d.Year() > 0
}

func readResult(db *database.DB, name, query string, parameters func(*http.Request) ([]any, bool)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json")
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
		args, valid := parameters(r)
		if err != nil || businessID < 1 || !valid {
			writeError(w, http.StatusBadRequest, "invalid forecast parameters")
			return
		}

		var response json.RawMessage
		err = db.QueryRow(r.Context(), query, append([]any{businessID, userID}, args...)...).Scan(&response)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "resource not found or access required")
		case err != nil:
			slog.ErrorContext(r.Context(), "forecast read failed", "forecast", name, "business_id", businessID)
			writeError(w, http.StatusInternalServerError, "could not read forecast")
		default:
			_, _ = w.Write(response)
		}
	})
}
