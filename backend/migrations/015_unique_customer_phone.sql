BEGIN;

ALTER TABLE customers ADD COLUMN phone_normalized text GENERATED ALWAYS AS (
    NULLIF(right(regexp_replace(phone, '[^0-9]', '', 'g'), 10), '')
) STORED;

DO $$
DECLARE
    conflicting_businesses bigint[];
BEGIN
    SELECT array_agg(DISTINCT business_id ORDER BY business_id)
    INTO conflicting_businesses
    FROM (
        SELECT business_id
        FROM customers
        WHERE deleted_at IS NULL AND phone_normalized IS NOT NULL
        GROUP BY business_id, phone_normalized
        HAVING count(*) > 1
    ) duplicates;
    IF conflicting_businesses IS NOT NULL THEN
        RAISE EXCEPTION 'Duplicate active customer phones in businesses %; resolve duplicates before migration', conflicting_businesses;
    END IF;
END $$;

CREATE UNIQUE INDEX customers_active_phone_unique
ON customers (business_id, phone_normalized)
WHERE phone_normalized IS NOT NULL AND deleted_at IS NULL;

COMMIT;
