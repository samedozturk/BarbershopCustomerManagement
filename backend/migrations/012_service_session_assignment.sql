BEGIN;

ALTER TABLE service_sessions
    ADD COLUMN assigned_membership_id BIGINT,
    ADD CONSTRAINT service_sessions_assigned_member_fk
        FOREIGN KEY (business_id, assigned_membership_id)
        REFERENCES business_memberships (business_id, id);

CREATE INDEX service_sessions_assigned_pending_idx
    ON service_sessions (business_id, assigned_membership_id, created_at, id)
    WHERE status = 'pending';

COMMIT;
