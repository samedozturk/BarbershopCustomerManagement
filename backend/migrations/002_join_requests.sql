BEGIN;

CREATE TABLE join_requests (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'approved', 'rejected')),
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at TIMESTAMPTZ,
    decided_by_membership_id BIGINT,
    FOREIGN KEY (business_id, decided_by_membership_id)
        REFERENCES business_memberships(business_id, id),
    CHECK (
        (status = 'pending' AND decided_at IS NULL AND decided_by_membership_id IS NULL)
        OR
        (status IN ('approved', 'rejected') AND decided_at IS NOT NULL AND decided_by_membership_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX join_requests_one_pending_per_user_idx
    ON join_requests (business_id, user_id)
    WHERE status = 'pending';

CREATE INDEX join_requests_business_status_idx
    ON join_requests (business_id, status, requested_at);

COMMIT;
