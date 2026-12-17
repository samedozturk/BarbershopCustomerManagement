BEGIN;

CREATE TABLE push_tokens (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token text NOT NULL UNIQUE CHECK (btrim(token) <> ''),
    platform text NOT NULL CHECK (platform IN ('ios', 'android')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX push_tokens_user_id_idx ON push_tokens (user_id);

CREATE TABLE push_outbox (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    business_id bigint NOT NULL,
    week_start date NOT NULL,
    membership_id bigint NOT NULL,
    token text NOT NULL REFERENCES push_tokens(token) ON DELETE CASCADE,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz,
    receipt_id text,
    receipt_attempts integer NOT NULL DEFAULT 0 CHECK (receipt_attempts >= 0),
    last_error text,
    FOREIGN KEY (business_id, week_start, membership_id)
        REFERENCES weekly_forecast_alert_receipts (business_id, week_start, membership_id) ON DELETE CASCADE,
    UNIQUE (business_id, week_start, membership_id, token)
);

CREATE INDEX push_outbox_due_idx ON push_outbox (next_attempt_at, id) WHERE status <> 'sent' OR receipt_id IS NOT NULL;
CREATE INDEX push_outbox_token_idx ON push_outbox (token);

COMMIT;
