ALTER TABLE service_sessions
    ADD COLUMN returning_event_id uuid,
    ADD COLUMN return_hold_until timestamptz,
    ADD CHECK ((returning_event_id IS NULL) = (return_hold_until IS NULL));
