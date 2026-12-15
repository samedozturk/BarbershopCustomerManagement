LEFT JOIN LATERAL (
    WITH visit_days AS (
        SELECT (v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day, max(v.visited_at) AS last_at
        FROM visits v
        WHERE v.business_id = c.business_id AND v.customer_id = c.id AND v.cancelled_at IS NULL
          AND v.visited_at <= statement_timestamp()
          AND (m.role = 'owner' OR v.employee_membership_id = m.id)
        GROUP BY 1
        ORDER BY day DESC
        LIMIT 5
    ), gaps AS (
        SELECT day, last_at, day - lag(day) OVER (ORDER BY day) AS gap
        FROM visit_days
    ), history AS (
        SELECT count(*) AS visit_day_count, max(last_at) AS last_visit_at,
               (statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date - max(day) AS days_since_last_visit,
               percentile_cont(0.5) WITHIN GROUP (ORDER BY gap) AS median_gap
        FROM gaps
    )
    SELECT last_visit_at, days_since_last_visit,
           CASE WHEN visit_day_count < 2 THEN 'insufficient'
                WHEN days_since_last_visit >= 60 THEN 'lost'
                WHEN days_since_last_visit > median_gap * 1.5
                  OR (days_since_last_visit >= 30 AND days_since_last_visit > median_gap) THEN 'at_risk'
                WHEN visit_day_count >= 3 AND median_gap <= 21 THEN 'frequent'
                ELSE 'regular' END AS segment
    FROM history
) s ON true
