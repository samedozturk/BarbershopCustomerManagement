COPY (
    WITH scope AS (
        SELECT id FROM businesses WHERE id = :'business_id'::bigint
    ), period AS (
        SELECT :'from_day'::date AS first_day,
               LEAST(:'to_day'::date, (now() AT TIME ZONE 'Europe/Istanbul')::date) AS end_day
    ), totals AS (
        SELECT (v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day,
               count(*) AS visit_count, (COALESCE(sum(charges.amount), 0) * 100)::bigint AS revenue_cents
        FROM scope s
        JOIN visits v ON v.business_id = s.id
        CROSS JOIN period p
        LEFT JOIN LATERAL (
            SELECT sum(price) AS amount FROM visit_services
            WHERE business_id = v.business_id AND visit_id = v.id
        ) charges ON true
        WHERE v.cancelled_at IS NULL
          AND v.visited_at >= (p.first_day::timestamp AT TIME ZONE 'Europe/Istanbul')
          AND v.visited_at < (p.end_day::timestamp AT TIME ZONE 'Europe/Istanbul')
        GROUP BY day
    )
    SELECT to_char(p.first_day + days.n, 'YYYY-MM-DD') AS day,
           COALESCE(t.visit_count, 0) AS visit_count, COALESCE(t.revenue_cents, 0) AS revenue_cents
    FROM scope
    CROSS JOIN period p
    CROSS JOIN generate_series(0, p.end_day - p.first_day - 1) AS days(n)
    LEFT JOIN totals t ON t.day = p.first_day + days.n
    ORDER BY days.n
) TO STDOUT WITH CSV HEADER;
