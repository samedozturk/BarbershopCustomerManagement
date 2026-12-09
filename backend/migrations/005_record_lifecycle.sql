BEGIN;

ALTER TABLE visits ADD COLUMN cancelled_at TIMESTAMPTZ;
ALTER TABLE customers ADD COLUMN deleted_at TIMESTAMPTZ;
ALTER TABLE business_memberships ADD COLUMN removed_at TIMESTAMPTZ;
ALTER TABLE users
    ALTER COLUMN email DROP NOT NULL,
    ALTER COLUMN password_hash DROP NOT NULL,
    ADD COLUMN deleted_at TIMESTAMPTZ,
    ADD COLUMN token_version BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN recovery_code_hash BYTEA,
    ADD CONSTRAINT users_active_credentials_check CHECK (
        (deleted_at IS NULL AND email IS NOT NULL AND password_hash IS NOT NULL)
        OR (deleted_at IS NOT NULL AND email IS NULL AND password_hash IS NULL AND recovery_code_hash IS NULL)
    );

COMMIT;
