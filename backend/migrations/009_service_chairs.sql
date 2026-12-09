BEGIN;

CREATE TABLE service_chairs (
    business_id BIGINT NOT NULL,
    membership_id BIGINT NOT NULL,
    camera_key TEXT NOT NULL CHECK (camera_key = btrim(camera_key) AND length(camera_key) BETWEEN 1 AND 100),
    PRIMARY KEY (business_id, membership_id),
    UNIQUE (business_id, camera_key),
    FOREIGN KEY (business_id, membership_id) REFERENCES business_memberships(business_id, id) ON DELETE CASCADE
);

COMMIT;
