-- migration:      20261228100100
-- description:    add audit columns, PENDING_CONFIRMATION state and reconciler access to DNS records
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

ALTER TABLE service_catalog.domain_dns_records
    ADD COLUMN IF NOT EXISTS created_by VARCHAR(256),
    ADD COLUMN IF NOT EXISTS updated_by VARCHAR(256);

ALTER TABLE service_catalog.domain_dns_records DROP CONSTRAINT IF EXISTS domain_dns_records_state_ck;
ALTER TABLE service_catalog.domain_dns_records
    ADD CONSTRAINT domain_dns_records_state_ck CHECK (state IN ('PENDING', 'APPLIED', 'FAILED', 'DELETE_PENDING', 'PENDING_CONFIRMATION')) NOT VALID;

CREATE OR REPLACE FUNCTION service_catalog.touch_domain_dns_records()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
DECLARE
    v_actor text := COALESCE(NULLIF(current_setting('app.actor_id', true), ''), 'system:service-catalog');
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.version <> OLD.version + 1 THEN
            RAISE EXCEPTION USING ERRCODE = '40001', MESSAGE = 'version must increase by one';
        END IF;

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

DROP TRIGGER IF EXISTS domain_dns_records_touch_trg ON service_catalog.domain_dns_records;
CREATE TRIGGER domain_dns_records_touch_trg
    BEFORE INSERT OR UPDATE ON service_catalog.domain_dns_records
    FOR EACH ROW EXECUTE FUNCTION service_catalog.touch_domain_dns_records();

DROP POLICY IF EXISTS domain_dns_records_tenant_isolation ON service_catalog.domain_dns_records;
CREATE POLICY domain_dns_records_tenant_isolation ON service_catalog.domain_dns_records FOR ALL TO svc_service_catalog
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
    );
GRANT SELECT ON service_catalog.domain_dns_records TO svc_platform_worker;
