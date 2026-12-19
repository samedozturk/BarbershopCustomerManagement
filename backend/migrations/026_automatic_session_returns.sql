BEGIN;

ALTER TABLE service_sessions ADD COLUMN returning_started_at timestamptz;

-- Resolve outstanding manual review by making each pending interval independently actionable.
UPDATE service_sessions
SET previous_event_id = NULL, awaits_next = FALSE
WHERE status = 'pending' AND (previous_event_id IS NOT NULL OR awaits_next);

ALTER TABLE service_sessions ADD COLUMN revision integer NOT NULL DEFAULT 0,
    ADD COLUMN original_ended_at timestamptz;

ALTER TABLE service_sessions
    DROP CONSTRAINT service_sessions_status_check,
    DROP CONSTRAINT service_sessions_check1,
    ADD CONSTRAINT service_sessions_lifecycle_check CHECK (
        (status = 'pending' AND reviewed_by_membership_id IS NULL AND reviewed_at IS NULL AND visit_id IS NULL)
        OR (status = 'confirmed' AND reviewed_by_membership_id IS NOT NULL AND reviewed_at IS NOT NULL AND visit_id IS NOT NULL)
        OR (status = 'dismissed' AND reviewed_by_membership_id IS NOT NULL AND reviewed_at IS NOT NULL AND visit_id IS NULL)
        OR (status = 'merged' AND merged_into_session_id IS NOT NULL
            AND reviewed_by_membership_id IS NULL AND reviewed_at IS NULL AND visit_id IS NULL)
    );

COMMIT;
