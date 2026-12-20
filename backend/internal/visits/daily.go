package visits

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) DailySummary() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		business, user, ok := requestIDs(w, r)
		if !ok {
			return
		}
		date := r.URL.Query().Get("date")
		if _, err := time.Parse(time.DateOnly, date); err != nil {
			writeError(w, 400, "invalid date")
			return
		}
		var data json.RawMessage
		err := h.service.repo.db.QueryRow(r.Context(), `WITH member AS (
            SELECT id,role FROM business_memberships WHERE business_id=$1 AND user_id=$2 AND removed_at IS NULL
        ), day_visits AS (
            SELECT v.id,v.customer_id,v.visited_at,coalesce(sum(vs.price),0) AS total
            FROM member m JOIN visits v ON v.business_id=$1 AND (m.role='owner' OR v.employee_membership_id=m.id)
            LEFT JOIN visit_services vs ON vs.business_id=v.business_id AND vs.visit_id=v.id
            WHERE v.cancelled_at IS NULL AND v.visited_at<=now()
            AND v.visited_at>=($3::date::timestamp AT TIME ZONE 'Europe/Istanbul')
            AND v.visited_at<(($3::date+1)::timestamp AT TIME ZONE 'Europe/Istanbul')
            GROUP BY v.id
        ), hours AS (
            SELECT extract(hour FROM visited_at AT TIME ZONE 'Europe/Istanbul')::int AS hour,count(*) AS n
            FROM day_visits GROUP BY 1
        )
        SELECT json_build_object('total_amount',coalesce(sum(d.total),0)::text,'visits',count(d.id),
            'customers',count(DISTINCT d.customer_id),'timed_visits',count(s.id),
            'average_seconds',round(avg(extract(epoch FROM coalesce(s.original_ended_at,s.ended_at)-s.started_at)
                + CASE WHEN s.original_ended_at IS NULL THEN 0 ELSE coalesce((
                    SELECT sum(extract(epoch FROM part.ended_at-part.started_at))
                    FROM service_sessions part WHERE part.business_id=s.business_id
                      AND part.merged_into_session_id=s.id AND part.status='merged'
                ),0) END)),
            'peak_hours',coalesce((SELECT json_agg(hour ORDER BY hour) FROM hours WHERE n=(SELECT max(n) FROM hours)),'[]'),
            'peak_count',(SELECT max(n) FROM hours))
        FROM member m LEFT JOIN day_visits d ON true
        LEFT JOIN service_sessions s ON s.business_id=$1 AND s.visit_id=d.id AND s.status='confirmed' AND s.event_id IS NOT NULL
        GROUP BY m.id`, business, user, date).Scan(&data)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "membership required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "daily summary failed", "error", err)
			writeError(w, 500, "summary unavailable")
			return
		}
		writeJSON(w, 200, data)
	})
}
