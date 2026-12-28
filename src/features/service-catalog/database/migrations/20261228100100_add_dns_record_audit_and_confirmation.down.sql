-- migration:      20261228100100
-- description:    revert: add audit columns, PENDING_CONFIRMATION state and reconciler access to DNS records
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

SELECT idp_shared.apply_tenant_isolation('service_catalog.domain_dns_records'::regclass, ARRAY['svc_service_catalog']::name[], 'tenant_id', false);
REVOKE SELECT ON service_catalog.domain_dns_records FROM svc_platform_worker;
CREATE OR REPLACE FUNCTION service_catalog.touch_domain_dns_records()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.version <> OLD.version + 1 THEN
            RAISE EXCEPTION USING ERRCODE = '40001', MESSAGE = 'version must increase by one';
        END IF;
        NEW.created_at := OLD.created_at;
    ELSE
        NEW.created_at := now();
    END IF;
    NEW.updated_at := now();
    RETURN NEW;
END $$;
UPDATE service_catalog.domain_dns_records SET state = 'PENDING', version = version + 1 WHERE state = 'PENDING_CONFIRMATION';
ALTER TABLE service_catalog.domain_dns_records DROP CONSTRAINT IF EXISTS domain_dns_records_state_ck;
ALTER TABLE service_catalog.domain_dns_records
    ADD CONSTRAINT domain_dns_records_state_ck CHECK (state IN ('PENDING', 'APPLIED', 'FAILED', 'DELETE_PENDING'));
ALTER TABLE service_catalog.domain_dns_records DROP COLUMN IF EXISTS created_by, DROP COLUMN IF EXISTS updated_by;
