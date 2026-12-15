BEGIN;

ALTER TABLE customers
    ADD COLUMN created_by_membership_id BIGINT,
    ADD CONSTRAINT customers_creator_membership_fk
        FOREIGN KEY (business_id, created_by_membership_id)
        REFERENCES business_memberships (business_id, id);

COMMIT;
