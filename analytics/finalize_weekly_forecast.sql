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
              f.actual_revenue_cents < f.revenue_low_cents AS revenue_below_expected,
              f.actual_visits > f.visit_high AS visits_above_expected,
              f.actual_revenue_cents > f.revenue_high_cents AS revenue_above_expected
), alerts AS (
    INSERT INTO weekly_forecast_alerts (
        business_id, week_start, visits_below_expected, revenue_below_expected,
        visits_above_expected, revenue_above_expected
    )
    SELECT business_id, week_start, visits_below_expected, revenue_below_expected,
           visits_above_expected, revenue_above_expected
    FROM closed
    WHERE visits_below_expected OR revenue_below_expected OR visits_above_expected OR revenue_above_expected
    RETURNING business_id, week_start
), receipts AS (
    INSERT INTO weekly_forecast_alert_receipts (business_id, week_start, membership_id, notified_at)
    SELECT a.business_id, a.week_start, m.id, now()
    FROM alerts a JOIN business_memberships m ON m.business_id = a.business_id
    WHERE m.role = 'owner' AND m.removed_at IS NULL
    ON CONFLICT (business_id, week_start, membership_id) DO NOTHING
    RETURNING business_id, week_start, membership_id
), queued AS (
    INSERT INTO push_outbox (business_id, week_start, membership_id, token)
    SELECT r.business_id, r.week_start, r.membership_id, t.token
    FROM receipts r
    JOIN business_memberships m ON m.id = r.membership_id
    JOIN push_tokens t ON t.user_id = m.user_id
    FOR SHARE OF t
    ON CONFLICT (business_id, week_start, membership_id, token) DO NOTHING
)
SELECT c.business_id, c.week_start, c.actual_visits, c.actual_revenue_cents,
       CASE WHEN c.visits_below_expected THEN 'below'
            WHEN c.visits_above_expected THEN 'above' ELSE 'within' END AS visits_vs_forecast,
       CASE WHEN c.revenue_below_expected THEN 'below'
            WHEN c.revenue_above_expected THEN 'above' ELSE 'within' END AS revenue_vs_forecast,
       recent.low_cents AS recent_revenue_low_cents, recent.high_cents AS recent_revenue_high_cents,
       c.actual_revenue_cents BETWEEN recent.low_cents AND recent.high_cents AS revenue_within_recent_range,
       a.business_id IS NOT NULL AS alert_created
FROM closed c
LEFT JOIN alerts a USING (business_id, week_start)
CROSS JOIN LATERAL (
    SELECT min(weekly.cents) AS low_cents, max(weekly.cents) AS high_cents
    FROM (
        SELECT COALESCE(sum(vs.price), 0) * 100 AS cents
        FROM generate_series(1, 4) AS weeks(n)
        LEFT JOIN visits v ON v.business_id = c.business_id AND v.cancelled_at IS NULL
            AND v.visited_at >= ((c.week_start - 7 * weeks.n)::timestamp AT TIME ZONE 'Europe/Istanbul')
            AND v.visited_at < ((c.week_start - 7 * (weeks.n - 1))::timestamp AT TIME ZONE 'Europe/Istanbul')
        LEFT JOIN visit_services vs ON vs.business_id = v.business_id AND vs.visit_id = v.id
        GROUP BY weeks.n
    ) weekly
) recent;
