BEGIN;

ALTER TABLE customers ADD COLUMN is_guest boolean NOT NULL DEFAULT false;

COMMIT;
