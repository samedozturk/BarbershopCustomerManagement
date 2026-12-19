BEGIN;

ALTER TABLE service_sessions
    ADD COLUMN false_detection boolean,
    ADD COLUMN suggestion_accepted boolean,
    ADD CHECK (NOT false_detection OR status = 'dismissed'),
    ADD CHECK (suggestion_accepted IS NULL OR status = 'confirmed');

CREATE INDEX service_sessions_feedback_idx ON service_sessions (business_id, reviewed_at)
    WHERE event_id IS NOT NULL AND reviewed_at IS NOT NULL;

ALTER TABLE face_embeddings ADD COLUMN learned boolean NOT NULL DEFAULT false;

COMMIT;
