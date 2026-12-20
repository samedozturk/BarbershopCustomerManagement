BEGIN;
ALTER TABLE service_sessions
    ADD COLUMN service_score smallint CHECK (service_score BETWEEN 0 AND 100),
    ADD COLUMN review_reason text CHECK (review_reason IN ('standing', 'break'));
COMMIT;
