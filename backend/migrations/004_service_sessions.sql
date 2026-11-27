BEGIN;

CREATE TABLE service_sessions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    suggested_customer_id BIGINT,
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'confirmed', 'dismissed')),
    reviewed_by_membership_id BIGINT,
    reviewed_at TIMESTAMPTZ,
    visit_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (started_at < ended_at),
    CHECK (
        (status = 'pending' AND reviewed_by_membership_id IS NULL AND reviewed_at IS NULL AND visit_id IS NULL)
        OR (status = 'confirmed' AND reviewed_by_membership_id IS NOT NULL AND reviewed_at IS NOT NULL AND visit_id IS NOT NULL)
        OR (status = 'dismissed' AND reviewed_by_membership_id IS NOT NULL AND reviewed_at IS NOT NULL AND visit_id IS NULL)
    ),
    FOREIGN KEY (business_id, suggested_customer_id)
        REFERENCES customers(business_id, id) ON DELETE CASCADE,
    FOREIGN KEY (business_id, reviewed_by_membership_id)
        REFERENCES business_memberships(business_id, id),
    FOREIGN KEY (business_id, visit_id)
        REFERENCES visits(business_id, id) ON DELETE CASCADE,
    UNIQUE (business_id, visit_id)
);

CREATE INDEX service_sessions_pending_idx
    ON service_sessions (business_id, created_at DESC)
    WHERE status = 'pending';

COMMIT;
