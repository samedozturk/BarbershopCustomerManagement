BEGIN;

CREATE TABLE business_forecasts (
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    start_date DATE NOT NULL,
    days INTEGER NOT NULL CHECK (days IN (1, 30)),
    result JSONB NOT NULL CHECK (jsonb_typeof(result) = 'object'),
    generated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (business_id, start_date, days)
);

CREATE TABLE intraday_forecasts (
    business_id BIGINT NOT NULL REFERENCES businesses(id) ON DELETE CASCADE,
    target_date DATE NOT NULL,
    result JSONB NOT NULL CHECK (jsonb_typeof(result) = 'object'),
    generated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (business_id, target_date)
);

CREATE TABLE customer_forecast_revisions (
    business_id BIGINT NOT NULL,
    customer_id BIGINT NOT NULL,
    revision BIGINT NOT NULL DEFAULT 1,
    PRIMARY KEY (business_id, customer_id),
    FOREIGN KEY (business_id, customer_id) REFERENCES customers(business_id, id) ON DELETE CASCADE
);

CREATE TABLE customer_return_forecasts (
    business_id BIGINT NOT NULL,
    customer_id BIGINT NOT NULL,
    revision BIGINT NOT NULL,
    result JSONB NOT NULL CHECK (jsonb_typeof(result) = 'object'),
    generated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (business_id, customer_id),
    FOREIGN KEY (business_id, customer_id) REFERENCES customers(business_id, id) ON DELETE CASCADE
);

CREATE FUNCTION advance_customer_forecast_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        INSERT INTO customer_forecast_revisions (business_id, customer_id)
        SELECT DISTINCT business_id, customer_id
        FROM (VALUES (OLD.business_id, OLD.customer_id), (NEW.business_id, NEW.customer_id)) AS changed(business_id, customer_id)
        ORDER BY business_id, customer_id
        ON CONFLICT (business_id, customer_id)
        DO UPDATE SET revision = customer_forecast_revisions.revision + 1;
    ELSIF TG_OP = 'DELETE' THEN
        INSERT INTO customer_forecast_revisions (business_id, customer_id)
        VALUES (OLD.business_id, OLD.customer_id)
        ON CONFLICT (business_id, customer_id)
        DO UPDATE SET revision = customer_forecast_revisions.revision + 1;
    ELSE
        INSERT INTO customer_forecast_revisions (business_id, customer_id)
        VALUES (NEW.business_id, NEW.customer_id)
        ON CONFLICT (business_id, customer_id)
        DO UPDATE SET revision = customer_forecast_revisions.revision + 1;
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER visits_customer_forecast_revision
AFTER INSERT OR DELETE OR UPDATE OF business_id, customer_id, visited_at, cancelled_at ON visits
FOR EACH ROW EXECUTE FUNCTION advance_customer_forecast_revision();

COMMIT;
