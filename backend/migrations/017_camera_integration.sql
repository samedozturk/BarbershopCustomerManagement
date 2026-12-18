BEGIN;

ALTER TABLE service_chairs
    ADD COLUMN stream_url text,
    ADD COLUMN assignment_id uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now(),
    ADD UNIQUE (business_id, stream_url);

ALTER TABLE service_sessions
    ADD COLUMN event_id uuid,
    ADD COLUMN source_assignment_id uuid,
    ADD COLUMN event_hash text,
    ADD UNIQUE (business_id, event_id),
    ADD CHECK (num_nonnulls(event_id, source_assignment_id, event_hash) IN (0, 3));

ALTER TABLE face_embeddings
    ALTER COLUMN consented_at DROP NOT NULL,
    ADD COLUMN enrolled_at timestamptz,
    ADD CHECK (consented_at IS NOT NULL OR enrolled_at IS NOT NULL);

CREATE TABLE face_enrollment_jobs (
    id uuid PRIMARY KEY,
    business_id bigint NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    customer_id bigint NOT NULL,
    requested_by_membership_id bigint NOT NULL,
    assignment_id uuid NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'failed', 'expired')),
    error_code text,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL DEFAULT (now() + interval '30 seconds'),
    finished_at timestamptz,
    FOREIGN KEY (business_id, customer_id) REFERENCES customers(business_id, id) ON DELETE CASCADE,
    FOREIGN KEY (business_id, requested_by_membership_id) REFERENCES business_memberships(business_id, id) ON DELETE CASCADE,
    CHECK ((status = 'pending') = (finished_at IS NULL))
);

CREATE UNIQUE INDEX face_enrollment_pending_camera ON face_enrollment_jobs (business_id, assignment_id) WHERE status = 'pending';
CREATE UNIQUE INDEX face_enrollment_pending_customer ON face_enrollment_jobs (business_id, customer_id) WHERE status = 'pending';

CREATE FUNCTION expire_replaced_camera_jobs() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' OR OLD.assignment_id IS DISTINCT FROM NEW.assignment_id THEN
        UPDATE face_enrollment_jobs SET status='failed',error_code='assignment_changed',finished_at=now()
        WHERE business_id=OLD.business_id AND assignment_id=OLD.assignment_id AND status='pending';
    END IF;
    RETURN NULL;
END;
$$;
CREATE TRIGGER service_chair_job_refresh AFTER UPDATE OF assignment_id OR DELETE ON service_chairs
    FOR EACH ROW EXECUTE FUNCTION expire_replaced_camera_jobs();

CREATE FUNCTION close_removed_member_camera() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM service_chairs WHERE business_id=NEW.business_id AND membership_id=NEW.id;
    UPDATE face_enrollment_jobs SET status='failed',error_code='assignment_changed',finished_at=now()
    WHERE business_id=NEW.business_id AND requested_by_membership_id=NEW.id AND status='pending';
    RETURN NULL;
END;
$$;
CREATE TRIGGER removed_member_camera AFTER UPDATE OF removed_at ON business_memberships
    FOR EACH ROW WHEN (OLD.removed_at IS NULL AND NEW.removed_at IS NOT NULL)
    EXECUTE FUNCTION close_removed_member_camera();

CREATE FUNCTION clear_deleted_customer_jobs() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM face_enrollment_jobs WHERE business_id=NEW.business_id AND customer_id=NEW.id;
    RETURN NULL;
END;
$$;
CREATE TRIGGER deleted_customer_jobs AFTER UPDATE OF deleted_at ON customers
    FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL)
    EXECUTE FUNCTION clear_deleted_customer_jobs();

COMMIT;
