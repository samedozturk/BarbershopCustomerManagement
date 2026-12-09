BEGIN;

-- Previously issued offline codes have no expiry and are no longer accepted.
UPDATE users SET recovery_code_hash = NULL WHERE recovery_code_hash IS NOT NULL;

ALTER TABLE users
    ADD COLUMN reset_code_expires_at TIMESTAMPTZ,
    ADD COLUMN reset_last_requested_at TIMESTAMPTZ,
    ADD COLUMN reset_hour_started_at TIMESTAMPTZ,
    ADD COLUMN reset_hour_count INTEGER NOT NULL DEFAULT 0;

CREATE TABLE password_reset_mail_quota (
    singleton BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    quota_day DATE NOT NULL,
    send_count INTEGER NOT NULL
);

INSERT INTO password_reset_mail_quota (quota_day, send_count)
VALUES ((now() AT TIME ZONE 'UTC')::date, 0);

COMMIT;
