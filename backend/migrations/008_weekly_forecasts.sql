BEGIN;

CREATE TABLE weekly_forecasts (
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    week_start DATE NOT NULL CHECK (EXTRACT(ISODOW FROM week_start) = 1),
    visit_low BIGINT NOT NULL CHECK (visit_low >= 0),
    visit_high BIGINT NOT NULL CHECK (visit_high >= visit_low),
    revenue_low_cents BIGINT NOT NULL CHECK (revenue_low_cents >= 0),
    revenue_high_cents BIGINT NOT NULL CHECK (revenue_high_cents >= revenue_low_cents),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finalized_at TIMESTAMPTZ,
    actual_visits BIGINT CHECK (actual_visits >= 0),
    actual_revenue_cents BIGINT CHECK (actual_revenue_cents >= 0),
    PRIMARY KEY (business_id, week_start),
    CHECK (created_at <= (week_start::timestamp AT TIME ZONE 'Europe/Istanbul')),
    CHECK (finalized_at IS NULL OR finalized_at >= ((week_start + 7)::timestamp AT TIME ZONE 'Europe/Istanbul')),
    CHECK ((finalized_at IS NULL) = (actual_visits IS NULL) AND
           (finalized_at IS NULL) = (actual_revenue_cents IS NULL))
);

CREATE TABLE weekly_forecast_alerts (
    business_id BIGINT NOT NULL,
    week_start DATE NOT NULL,
    visits_below_expected BOOLEAN NOT NULL,
    revenue_below_expected BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (business_id, week_start),
    FOREIGN KEY (business_id, week_start) REFERENCES weekly_forecasts(business_id, week_start) ON DELETE CASCADE,
    CHECK (visits_below_expected OR revenue_below_expected)
);

CREATE TABLE weekly_forecast_alert_receipts (
    business_id BIGINT NOT NULL,
    week_start DATE NOT NULL,
    membership_id BIGINT NOT NULL,
    notified_at TIMESTAMPTZ,
    seen_at TIMESTAMPTZ,
    PRIMARY KEY (business_id, week_start, membership_id),
    FOREIGN KEY (business_id, week_start) REFERENCES weekly_forecast_alerts(business_id, week_start) ON DELETE CASCADE,
    FOREIGN KEY (business_id, membership_id) REFERENCES business_memberships(business_id, id) ON DELETE CASCADE,
    CHECK (notified_at IS NOT NULL OR seen_at IS NOT NULL)
);

COMMIT;
