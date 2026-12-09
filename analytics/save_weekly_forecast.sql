INSERT INTO weekly_forecasts (
    business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents
)
VALUES (:'business_id'::bigint, :'week_start'::date,
        :'visit_low'::bigint, :'visit_high'::bigint,
        :'revenue_low_cents'::bigint, :'revenue_high_cents'::bigint)
ON CONFLICT (business_id, week_start) DO NOTHING
RETURNING business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents;
