-- migration:      20261228100000
-- description:    add audit columns and trigger to app_domains
-- author:         platform-core
-- date:           2026-12-28T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE service_catalog.app_domains
    ADD COLUMN IF NOT EXISTS created_by VARCHAR(256),
    ADD COLUMN IF NOT EXISTS updated_by VARCHAR(256);

CREATE OR REPLACE FUNCTION service_catalog.touch_app_domains()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
DECLARE
    v_actor text := COALESCE(NULLIF(current_setting('app.actor_id', true), ''), 'system:service-catalog');
BEGIN
    IF TG_OP = 'UPDATE' THEN
        NEW.created_at := OLD.created_at;
        NEW.created_by := OLD.created_by;
    ELSE
        NEW.created_at := now();
        NEW.created_by := v_actor;
    END IF;
    NEW.updated_at := now();
    NEW.updated_by := v_actor;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS app_domains_touch_trg ON service_catalog.app_domains;
CREATE TRIGGER app_domains_touch_trg
    BEFORE INSERT OR UPDATE ON service_catalog.app_domains
    FOR EACH ROW EXECUTE FUNCTION service_catalog.touch_app_domains();
