BEGIN;

ALTER TABLE service_sessions ADD UNIQUE (business_id, id);

CREATE TABLE service_session_candidates (
    business_id bigint NOT NULL,
    session_id bigint NOT NULL,
    customer_id bigint NOT NULL,
    rank smallint NOT NULL CHECK (rank BETWEEN 1 AND 3),
    PRIMARY KEY (business_id, session_id, rank),
    UNIQUE (business_id, session_id, customer_id),
    FOREIGN KEY (business_id, session_id) REFERENCES service_sessions (business_id, id) ON DELETE CASCADE,
    FOREIGN KEY (business_id, customer_id) REFERENCES customers (business_id, id) ON DELETE CASCADE
);

COMMIT;
