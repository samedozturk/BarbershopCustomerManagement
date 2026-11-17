BEGIN;

CREATE TABLE business_invitations (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    invited_by_membership_id BIGINT NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at TIMESTAMPTZ NOT NULL,
    accepted_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    accepted_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (business_id, invited_by_membership_id)
        REFERENCES business_memberships(business_id, id),
    CHECK (accepted_at IS NULL OR revoked_at IS NULL)
);

CREATE INDEX business_invitations_business_idx
    ON business_invitations (business_id, created_at DESC);

COMMIT;
