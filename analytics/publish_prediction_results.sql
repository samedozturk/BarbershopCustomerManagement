INSERT INTO business_forecasts (business_id, start_date, days, result, generated_at)
SELECT :'business_id'::bigint, target, key::integer, result, :'generated_at'::timestamptz
FROM prediction_batch WHERE kind = 'business'
ON CONFLICT (business_id, start_date, days) DO UPDATE
SET result = EXCLUDED.result, generated_at = EXCLUDED.generated_at
WHERE business_forecasts.generated_at < EXCLUDED.generated_at;

INSERT INTO intraday_forecasts (business_id, target_date, result, generated_at)
SELECT :'business_id'::bigint, target, result, :'generated_at'::timestamptz
FROM prediction_batch WHERE kind = 'intraday'
ON CONFLICT (business_id, target_date) DO UPDATE
SET result = EXCLUDED.result, generated_at = EXCLUDED.generated_at
WHERE intraday_forecasts.generated_at < EXCLUDED.generated_at;

INSERT INTO daily_activity_forecasts (business_id, membership_id, target_date, visit_count, revenue_cents, intraday, generated_at)
SELECT :'business_id'::bigint, b.key, b.target, (b.result->>'visit_count')::numeric,
       (b.result->>'revenue_cents')::bigint, b.result->'intraday', :'generated_at'::timestamptz
FROM prediction_batch b
WHERE b.kind = 'activity'
  AND (b.key IS NULL OR EXISTS (
      SELECT 1 FROM business_memberships m WHERE m.business_id = :'business_id'::bigint
      AND m.id = b.key AND m.role = 'employee' AND m.removed_at IS NULL
  ))
ON CONFLICT (business_id, membership_id, target_date) DO UPDATE
SET visit_count = EXCLUDED.visit_count, revenue_cents = EXCLUDED.revenue_cents,
    intraday = EXCLUDED.intraday, generated_at = EXCLUDED.generated_at
WHERE daily_activity_forecasts.generated_at < EXCLUDED.generated_at;

INSERT INTO customer_return_forecasts (business_id, customer_id, revision, result, generated_at)
SELECT c.business_id, c.id, batch.revision, batch.result, :'generated_at'::timestamptz
FROM prediction_batch batch
JOIN customers c ON c.business_id = :'business_id'::bigint AND c.id = batch.key AND c.deleted_at IS NULL
LEFT JOIN customer_forecast_revisions r ON r.business_id = c.business_id AND r.customer_id = c.id
WHERE batch.kind = 'customer' AND batch.revision = COALESCE(r.revision, 0)
ON CONFLICT (business_id, customer_id) DO UPDATE
SET revision = EXCLUDED.revision, result = EXCLUDED.result, generated_at = EXCLUDED.generated_at
WHERE customer_return_forecasts.generated_at < EXCLUDED.generated_at;

COMMIT;
