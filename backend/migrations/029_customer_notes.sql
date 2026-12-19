BEGIN;

CREATE TABLE customer_notes (
    business_id bigint NOT NULL,
    customer_id bigint NOT NULL,
    membership_id bigint NOT NULL,
    note text NOT NULL,
    revision bigint NOT NULL DEFAULT 1,
    PRIMARY KEY (business_id, customer_id, membership_id),
    FOREIGN KEY (business_id, customer_id) REFERENCES customers(business_id, id) ON DELETE CASCADE,
    FOREIGN KEY (business_id, membership_id) REFERENCES business_memberships(business_id, id) ON DELETE CASCADE
);

CREATE FUNCTION erase_private_customer_notes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME = 'customers' THEN
        DELETE FROM customer_notes WHERE business_id=NEW.business_id AND customer_id=NEW.id;
    ELSE
        DELETE FROM customer_notes WHERE business_id=NEW.business_id AND membership_id=NEW.id;
    END IF;
    RETURN NULL;
END;
$$;
CREATE TRIGGER erase_notes_on_customer_delete AFTER UPDATE OF deleted_at ON customers
    FOR EACH ROW WHEN (NEW.deleted_at IS NOT NULL) EXECUTE FUNCTION erase_private_customer_notes();
CREATE TRIGGER erase_notes_on_member_removal AFTER UPDATE OF removed_at ON business_memberships
    FOR EACH ROW WHEN (NEW.removed_at IS NOT NULL) EXECUTE FUNCTION erase_private_customer_notes();

COMMIT;
