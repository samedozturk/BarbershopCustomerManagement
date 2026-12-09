BEGIN;

CREATE TABLE visit_return_ratings (
    business_id BIGINT NOT NULL,
    visit_id BIGINT NOT NULL,
    customer_id BIGINT NOT NULL,
    likelihood TEXT NOT NULL CHECK (likelihood IN ('low', 'medium', 'high', 'unsure')),
    rated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (business_id, visit_id),
    FOREIGN KEY (business_id, visit_id) REFERENCES visits(business_id, id) ON DELETE CASCADE,
    FOREIGN KEY (business_id, customer_id) REFERENCES customers(business_id, id) ON DELETE CASCADE
);

CREATE INDEX visit_return_ratings_customer_idx ON visit_return_ratings (business_id, customer_id);

COMMIT;
