WITH member AS (
    SELECT business_id, id, role FROM business_memberships
    WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL
), dates AS (
    SELECT $3::text::date AS start_on, $4::text::date AS end_on,
           $5::text::date AS compare_start_on, $6::text::date AS compare_end_on
), bounds AS (
    SELECT *,
           start_on::timestamp AT TIME ZONE 'Europe/Istanbul' AS starts_at,
           end_on::timestamp AT TIME ZONE 'Europe/Istanbul' AS ends_at,
           compare_start_on::timestamp AT TIME ZONE 'Europe/Istanbul' AS compare_starts_at,
           compare_end_on::timestamp AT TIME ZONE 'Europe/Istanbul' AS compare_ends_at
    FROM dates
), period_visits AS (
    SELECT v.id, v.business_id, v.employee_membership_id, (v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day,
           v.visited_at >= b.starts_at AS is_current
    FROM member m
    JOIN visits v USING (business_id)
    CROSS JOIN bounds b
    WHERE (m.role = 'owner' OR v.employee_membership_id = m.id) AND v.cancelled_at IS NULL AND (
        (v.visited_at >= b.starts_at AND v.visited_at < b.ends_at)
        OR (v.visited_at >= b.compare_starts_at AND v.visited_at < b.compare_ends_at)
    )
), charges AS (
    SELECT v.id, v.day, v.is_current, v.business_id, v.employee_membership_id, vs.service_id, vs.price
    FROM period_visits v
    LEFT JOIN visit_services vs ON vs.visit_id = v.id AND vs.business_id = v.business_id
), visit_totals AS (
    SELECT id, day, is_current, employee_membership_id, COALESCE(sum(price), 0.00) AS amount
    FROM charges GROUP BY id, day, is_current, employee_membership_id
), totals AS (
    SELECT count(*) FILTER (WHERE is_current) AS visits,
           count(*) FILTER (WHERE NOT is_current) AS compare_visits,
           COALESCE(sum(amount) FILTER (WHERE is_current), 0.00) AS amount,
           COALESCE(sum(amount) FILTER (WHERE NOT is_current), 0.00) AS compare_amount,
           round(avg(amount) FILTER (WHERE is_current), 2) AS average,
           round(avg(amount) FILTER (WHERE NOT is_current), 2) AS compare_average
    FROM visit_totals
), daily AS (
    SELECT day, count(*) AS visits, sum(amount) AS amount
    FROM visit_totals WHERE is_current GROUP BY day
), employee_totals AS (
    SELECT employee_membership_id, count(*) AS visits, sum(amount) AS amount,
           round(avg(amount), 2) AS average
    FROM visit_totals
    WHERE is_current AND EXISTS (SELECT 1 FROM member WHERE role = 'owner')
    GROUP BY employee_membership_id
), service_totals AS (
    SELECT s.id, s.name, count(*) AS uses, sum(c.price) AS amount
    FROM charges c
    JOIN services s ON s.business_id = c.business_id AND s.id = c.service_id
    WHERE c.is_current
    GROUP BY s.id, s.name
), customer_visits AS (
    SELECT v.customer_id, v.visited_at,
           row_number() OVER history AS visit_number,
           lag(v.visited_at) OVER history AS previous_at
    FROM member m
    JOIN visits v USING (business_id)
    JOIN customers c ON c.business_id = v.business_id AND c.id = v.customer_id
    CROSS JOIN bounds b
    WHERE (m.role = 'owner' OR v.employee_membership_id = m.id) AND v.cancelled_at IS NULL AND c.deleted_at IS NULL AND v.visited_at < b.ends_at
    WINDOW history AS (PARTITION BY v.customer_id ORDER BY v.visited_at, v.id)
), customer_activity AS (
    SELECT count(*) FILTER (WHERE v.visit_number = 1) AS new_count,
           count(DISTINCT v.customer_id) FILTER (WHERE v.visit_number > 1 AND v.previous_at < b.starts_at) AS returning_count,
           round((percentile_cont(0.5) WITHIN GROUP (
               ORDER BY extract(epoch FROM (v.visited_at - v.previous_at)) / 86400
           ) FILTER (WHERE v.previous_at IS NOT NULL))::numeric, 2) AS median_gap_days
    FROM customer_visits v CROSS JOIN bounds b
    WHERE v.visited_at >= b.starts_at
), last_visits AS (
    SELECT customer_id, max(visited_at) AS last_at
    FROM customer_visits GROUP BY customer_id
), inactive AS (
    SELECT v.customer_id, v.last_at, b.end_on - (v.last_at AT TIME ZONE 'Europe/Istanbul')::date AS days_since_last_visit
    FROM last_visits v CROSS JOIN bounds b
    WHERE b.end_on - (v.last_at AT TIME ZONE 'Europe/Istanbul')::date >= $10::integer
), inactive_page AS (
    SELECT * FROM inactive ORDER BY last_at, customer_id LIMIT $8::bigint OFFSET $9::bigint
)
SELECT jsonb_build_object(
    'time_zone', 'Europe/Istanbul',
    'current_period', jsonb_build_object(
        'from', b.start_on, 'to', b.end_on, 'visit_count', t.visits,
        'total_amount', t.amount::text, 'average_amount', t.average::text),
    'comparison_period', jsonb_build_object(
        'from', b.compare_start_on, 'to', b.compare_end_on, 'visit_count', t.compare_visits,
        'total_amount', t.compare_amount::text, 'average_amount', t.compare_average::text),
    'change', jsonb_build_object(
        'visit_count', t.visits - t.compare_visits, 'total_amount', (t.amount - t.compare_amount)::text,
        'average_amount', (t.average - t.compare_average)::text),
    'daily', (
        SELECT jsonb_agg(jsonb_build_object(
            'date', b.start_on + days.n, 'visit_count', COALESCE(d.visits, 0),
            'total_amount', COALESCE(d.amount, 0.00)::text
        ) ORDER BY days.n)
        FROM generate_series(0, b.end_on - b.start_on - 1) AS days(n)
        LEFT JOIN daily d ON d.day = b.start_on + days.n
    ),
    'employees', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'membership_id', e.employee_membership_id, 'email', u.email,
            'visit_count', e.visits, 'total_amount', e.amount::text, 'average_amount', e.average::text
        ) ORDER BY e.amount DESC, e.employee_membership_id NULLS LAST)
        FROM employee_totals e
        LEFT JOIN business_memberships em ON em.business_id = m.business_id AND em.id = e.employee_membership_id
        LEFT JOIN users u ON u.id = em.user_id AND u.deleted_at IS NULL
    ), '[]'::jsonb),
    'services', COALESCE((
        SELECT jsonb_agg(jsonb_build_object(
            'service_id', id, 'name', name, 'use_count', uses, 'total_amount', amount::text
        ) ORDER BY amount DESC, id)
        FROM service_totals
    ), '[]'::jsonb),
    'customers', jsonb_build_object(
        'new_count', a.new_count, 'returning_count', a.returning_count, 'median_visit_gap_days', a.median_gap_days,
        'inactive', jsonb_build_object(
            'threshold_days', $10::integer, 'page', $7::bigint, 'page_size', $8::bigint,
            'total', (SELECT count(*) FROM inactive),
            'items', COALESCE((
                SELECT jsonb_agg(jsonb_build_object(
                    'customer_id', p.customer_id, 'name', c.name,
                    'last_visit_at', p.last_at, 'days_since_last_visit', p.days_since_last_visit
                ) ORDER BY p.last_at, p.customer_id)
                FROM inactive_page p
                JOIN customers c ON c.business_id = m.business_id AND c.id = p.customer_id
            ), '[]'::jsonb)
        )
    )
)
FROM member m CROSS JOIN bounds b CROSS JOIN totals t CROSS JOIN customer_activity a
