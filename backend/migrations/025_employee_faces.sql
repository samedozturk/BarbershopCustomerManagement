ALTER TABLE face_enrollment_jobs
    ALTER COLUMN customer_id DROP NOT NULL;

CREATE TABLE employee_face_embeddings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    business_id bigint NOT NULL,
    membership_id bigint NOT NULL,
    model_version text NOT NULL,
    embedding vector(128) NOT NULL,
    FOREIGN KEY (business_id, membership_id) REFERENCES business_memberships(business_id, id) ON DELETE CASCADE
);

CREATE INDEX employee_faces_lookup ON employee_face_embeddings (business_id, membership_id, model_version);

CREATE FUNCTION clear_removed_employee_faces() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM employee_face_embeddings WHERE business_id=NEW.business_id AND membership_id=NEW.id;
    RETURN NULL;
END;
$$;

CREATE TRIGGER removed_employee_faces AFTER UPDATE OF removed_at ON business_memberships
    FOR EACH ROW WHEN (OLD.removed_at IS NULL AND NEW.removed_at IS NOT NULL)
    EXECUTE FUNCTION clear_removed_employee_faces();

ALTER TABLE business_memberships ADD COLUMN employee_face_requested_at timestamptz;
