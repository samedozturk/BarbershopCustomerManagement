BEGIN;

ALTER TABLE service_sessions ADD COLUMN previous_event_id uuid;
ALTER TABLE service_sessions ADD COLUMN awaits_next boolean NOT NULL DEFAULT false;
ALTER TABLE service_sessions ADD COLUMN merged_into_session_id bigint;
ALTER TABLE service_sessions ADD FOREIGN KEY (business_id, merged_into_session_id)
    REFERENCES service_sessions(business_id, id) ON DELETE CASCADE;
CREATE UNIQUE INDEX service_sessions_previous_event_idx ON service_sessions(business_id, previous_event_id)
    WHERE previous_event_id IS NOT NULL;

COMMIT;
