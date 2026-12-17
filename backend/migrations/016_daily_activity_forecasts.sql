BEGIN;

CREATE TABLE daily_activity_forecasts (
    business_id bigint NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    membership_id bigint,
    target_date date NOT NULL,
    visit_count numeric CHECK (visit_count >= 0),
    revenue_cents bigint CHECK (revenue_cents >= 0),
    intraday jsonb CHECK (jsonb_typeof(intraday) = 'object'),
    generated_at timestamptz NOT NULL,
    FOREIGN KEY (business_id, membership_id) REFERENCES business_memberships(business_id, id) ON DELETE CASCADE,
    UNIQUE NULLS NOT DISTINCT (business_id, membership_id, target_date),
    CHECK (generated_at < target_date::timestamp AT TIME ZONE 'Europe/Istanbul'),
    CHECK ((visit_count IS NULL) = (revenue_cents IS NULL)),
    CHECK (visit_count IS NOT NULL OR intraday IS NOT NULL)
);

COMMIT;
