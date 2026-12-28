-- migration:      20261228100300
-- description:    create per-tenant DNS settings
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

CREATE TABLE IF NOT EXISTS service_catalog.dns_settings (
    tenant_id VARCHAR(128) NOT NULL,
    requests_per_second INTEGER NOT NULL,
    route53_signing_region VARCHAR(32) NOT NULL,
    reconcile_after_seconds INTEGER NOT NULL,
    reconcile_batch_size INTEGER NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_by VARCHAR(256),
    updated_by VARCHAR(256),
    CONSTRAINT dns_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT dns_settings_rate_ck CHECK (requests_per_second > 0),
    CONSTRAINT dns_settings_region_ck CHECK (route53_signing_region ~ '^[a-z]{2}(-[a-z]+)+-[0-9]$'),
    CONSTRAINT dns_settings_after_ck CHECK (reconcile_after_seconds > 0),
    CONSTRAINT dns_settings_batch_ck CHECK (reconcile_batch_size > 0)
);

CREATE OR REPLACE FUNCTION service_catalog.touch_dns_settings()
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

DROP TRIGGER IF EXISTS dns_settings_touch_trg ON service_catalog.dns_settings;
CREATE TRIGGER dns_settings_touch_trg
    BEFORE INSERT OR UPDATE ON service_catalog.dns_settings
    FOR EACH ROW EXECUTE FUNCTION service_catalog.touch_dns_settings();

SELECT idp_shared.apply_tenant_isolation('service_catalog.dns_settings'::regclass, ARRAY['svc_service_catalog']::name[], 'tenant_id', false);
REVOKE ALL ON service_catalog.dns_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON service_catalog.dns_settings TO svc_service_catalog;
DROP POLICY IF EXISTS dns_settings_tenant_isolation ON service_catalog.dns_settings;
CREATE POLICY dns_settings_tenant_isolation ON service_catalog.dns_settings FOR ALL TO svc_service_catalog
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
    );
GRANT SELECT ON service_catalog.dns_settings TO svc_platform_worker;
