BEGIN;

ALTER TABLE face_embeddings ADD COLUMN source_session_id bigint;
ALTER TABLE face_embeddings ADD FOREIGN KEY (business_id, source_session_id)
    REFERENCES service_sessions(business_id, id) ON DELETE CASCADE;
CREATE INDEX face_embeddings_source_session_idx ON face_embeddings(business_id, source_session_id)
    WHERE source_session_id IS NOT NULL;

COMMIT;
