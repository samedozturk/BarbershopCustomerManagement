COPY (
    SELECT statement_timestamp() AS snapshot_at,
           (statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date AS today,
           (v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day,
           extract(hour FROM v.visited_at AT TIME ZONE 'Europe/Istanbul')::integer AS hour,
           c.id AS customer_id, COALESCE(r.revision, 0) AS revision,
           (COALESCE(charges.amount, 0) * 100)::bigint AS revenue_cents,
           v.employee_membership_id AS membership_id
    FROM businesses b
    LEFT JOIN visits v ON v.business_id = b.id AND v.cancelled_at IS NULL
        AND v.visited_at >= (:'history_from'::date::timestamp AT TIME ZONE 'Europe/Istanbul')
        AND v.visited_at <= statement_timestamp()
    LEFT JOIN customers c ON c.business_id = v.business_id AND c.id = v.customer_id AND c.deleted_at IS NULL
    LEFT JOIN customer_forecast_revisions r ON r.business_id = c.business_id AND r.customer_id = c.id
    LEFT JOIN LATERAL (
        SELECT sum(price) AS amount FROM visit_services WHERE business_id = v.business_id AND visit_id = v.id
    ) charges ON true
    WHERE b.id = :'business_id'::bigint
    UNION ALL
    SELECT statement_timestamp(), (statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date,
           NULL::date, NULL::integer, c.id, COALESCE(r.revision, 0), 0::bigint, NULL::bigint
    FROM customer_return_forecasts f
    JOIN customers c ON c.business_id = f.business_id AND c.id = f.customer_id AND c.deleted_at IS NULL
    LEFT JOIN customer_forecast_revisions r ON r.business_id = c.business_id AND r.customer_id = c.id
    WHERE f.business_id = :'business_id'::bigint
) TO STDOUT WITH CSV HEADER;
