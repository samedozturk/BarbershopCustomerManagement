WITH member AS (
    SELECT m.business_id, m.id, m.role,
           statement_timestamp() AS now_at,
           (statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date AS today
    FROM business_memberships m
    WHERE m.business_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL
), actuals AS (
    SELECT (v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day, count(*) AS visits,
           COALESCE(sum(charges.cents), 0)::bigint AS revenue_cents
    FROM member m
    JOIN visits v ON v.business_id = m.business_id AND v.cancelled_at IS NULL
        AND (m.role = 'owner' OR v.employee_membership_id = m.id)
        AND v.visited_at >= (m.today - ($3::integer - 1))::timestamp AT TIME ZONE 'Europe/Istanbul'
        AND v.visited_at <= m.now_at
    LEFT JOIN LATERAL (
        SELECT sum(vs.price) * 100 AS cents FROM visit_services vs WHERE vs.business_id = v.business_id AND vs.visit_id = v.id
    ) charges ON true
    GROUP BY day
), series AS (
    SELECT COALESCE(jsonb_agg(jsonb_build_object(
        'date', d.day,
        'actual', CASE WHEN d.day <= m.today THEN jsonb_build_object(
            'visit_count', COALESCE(a.visits, 0), 'revenue_cents', COALESCE(a.revenue_cents, 0)) END,
        'forecast', CASE WHEN f.visit_count IS NOT NULL THEN jsonb_build_object(
            'visit_count', f.visit_count, 'revenue_cents', f.revenue_cents) END
    ) ORDER BY d.day), '[]'::jsonb) AS points
    FROM member m
    CROSS JOIN LATERAL (SELECT m.today + offset_day AS day FROM generate_series(1 - $3::integer, 1) offset_day) d
    LEFT JOIN actuals a ON a.day = d.day
    LEFT JOIN daily_activity_forecasts f ON f.business_id = m.business_id AND f.target_date = d.day
        AND f.membership_id IS NOT DISTINCT FROM CASE WHEN m.role = 'employee' THEN m.id END
)
SELECT jsonb_build_object('today', m.today, 'tomorrow', m.today + 1, 'series', s.points,
    'intraday', COALESCE(f.intraday, legacy.result))
FROM member m CROSS JOIN series s
LEFT JOIN daily_activity_forecasts f ON f.business_id = m.business_id AND f.target_date = m.today + 1
    AND f.membership_id IS NOT DISTINCT FROM CASE WHEN m.role = 'employee' THEN m.id END
LEFT JOIN intraday_forecasts legacy ON m.role = 'owner' AND legacy.business_id = m.business_id AND legacy.target_date = m.today + 1;
