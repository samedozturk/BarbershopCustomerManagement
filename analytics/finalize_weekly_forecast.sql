WITH period AS (
    SELECT business_id, week_start,
           week_start::timestamp AT TIME ZONE 'Europe/Istanbul' AS starts_at,
           (week_start + 7)::timestamp AT TIME ZONE 'Europe/Istanbul' AS ends_at
    FROM weekly_forecasts
    WHERE business_id = :'business_id'::bigint AND week_start = :'week_start'::date AND finalized_at IS NULL
), totals AS (
    SELECT p.business_id, p.week_start, count(v.id) AS visits,
           COALESCE(sum(charges.amount), 0) * 100 AS revenue_cents
    FROM period p
    LEFT JOIN visits v ON v.business_id = p.business_id AND v.cancelled_at IS NULL
        AND v.visited_at >= p.starts_at AND v.visited_at < p.ends_at
    LEFT JOIN LATERAL (
        SELECT sum(price) AS amount FROM visit_services
        WHERE business_id = v.business_id AND visit_id = v.id
    ) charges ON true
    WHERE p.ends_at <= now()
    GROUP BY p.business_id, p.week_start
), closed AS (
    UPDATE weekly_forecasts f
    SET finalized_at = now(), actual_visits = t.visits, actual_revenue_cents = t.revenue_cents
    FROM totals t
    WHERE f.business_id = t.business_id AND f.week_start = t.week_start AND f.finalized_at IS NULL
    RETURNING f.business_id, f.week_start, f.actual_visits, f.actual_revenue_cents,
              f.actual_visits < f.visit_low AS visits_below_expected,
              f.actual_revenue_cents < f.revenue_low_cents AS revenue_below_expected
), alerts AS (
    INSERT INTO weekly_forecast_alerts (business_id, week_start, visits_below_expected, revenue_below_expected)
    SELECT business_id, week_start, visits_below_expected, revenue_below_expected
    FROM closed
    WHERE visits_below_expected OR revenue_below_expected
    RETURNING business_id, week_start
)
SELECT c.*, a.business_id IS NOT NULL AS alert_created
FROM closed c
LEFT JOIN alerts a USING (business_id, week_start);
