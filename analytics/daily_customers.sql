BEGIN READ ONLY;
SET LOCAL statement_timeout = '15s';

COPY (
    WITH scope AS (
        SELECT id FROM businesses WHERE id = :'business_id'::bigint
    ), period AS (
        SELECT :'from_day'::date AS first_day, :'to_day'::date AS end_day
    ), counts AS (
        SELECT (v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day,
               count(DISTINCT v.customer_id) AS customer_count
        FROM scope s
        JOIN visits v ON v.business_id = s.id
        CROSS JOIN period p
        WHERE v.cancelled_at IS NULL
          AND v.visited_at >= (p.first_day::timestamp AT TIME ZONE 'Europe/Istanbul')
          AND v.visited_at < (p.end_day::timestamp AT TIME ZONE 'Europe/Istanbul')
        GROUP BY day
    )
    SELECT to_char(p.first_day + days.n, 'YYYY-MM-DD') AS day,
           COALESCE(c.customer_count, 0) AS customer_count
    FROM scope
    CROSS JOIN period p
    CROSS JOIN generate_series(0, p.end_day - p.first_day - 1) AS days(n)
    LEFT JOIN counts c ON c.day = p.first_day + days.n
    ORDER BY days.n
) TO STDOUT WITH CSV HEADER;

COMMIT;
