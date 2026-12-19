ALTER TABLE push_outbox
    ALTER COLUMN week_start DROP NOT NULL,
    ADD COLUMN session_id bigint,
    ADD FOREIGN KEY (business_id, session_id) REFERENCES service_sessions (business_id, id) ON DELETE CASCADE,
    ADD CHECK ((week_start IS NULL) <> (session_id IS NULL)),
    ADD UNIQUE (business_id, session_id, membership_id, token);
