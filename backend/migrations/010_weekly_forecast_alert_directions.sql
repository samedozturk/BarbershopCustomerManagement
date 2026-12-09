BEGIN;

ALTER TABLE weekly_forecast_alerts
    ADD COLUMN visits_above_expected BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN revenue_above_expected BOOLEAN NOT NULL DEFAULT false,
    DROP CONSTRAINT weekly_forecast_alerts_check,
    ADD CONSTRAINT weekly_forecast_alerts_direction_check CHECK (
        (visits_below_expected OR revenue_below_expected OR visits_above_expected OR revenue_above_expected)
        AND NOT (visits_below_expected AND visits_above_expected)
        AND NOT (revenue_below_expected AND revenue_above_expected)
    );

COMMIT;
