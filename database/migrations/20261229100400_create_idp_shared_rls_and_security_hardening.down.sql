-- migration:      20261229100400
-- description:    revert RLS hardening migration (ON DELETE RESTRICT remains forward-only per DC-18)
-- author:         platform-core
-- date:           2026-12-29T10:04:00Z
-- reversible:     PARTIAL
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER FUNCTION platform.prune_expired_records(INT) SET search_path = pg_catalog, public, platform;
ALTER FUNCTION platform.offboard_tenant(TEXT, INT) SET search_path = pg_catalog, public, platform;

DROP POLICY IF EXISTS service_catalog_outbox_tenant_isolation ON service_catalog.outbox;
ALTER TABLE service_catalog.outbox DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS p_id_tenant_ref_tenant ON identity_integration.tenant_ref;
ALTER TABLE identity_integration.tenant_ref DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS p_is_tenant_ref_tenant ON image_security.tenant_ref;
ALTER TABLE image_security.tenant_ref DISABLE ROW LEVEL SECURITY;

DO $$
DECLARE
    spec RECORD;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('deployment_strategies', 'outbox'),
        ('deployment_strategies', 'processed_events'),
        ('disaster_recovery', 'outbox'),
        ('disaster_recovery', 'processed_events'),
        ('gitops_reconciliation', 'outbox'),
        ('gitops_reconciliation', 'processed_events'),
        ('kubernetes_workload_provisioning', 'outbox'),
        ('kubernetes_workload_provisioning', 'processed_events'),
        ('platform_regime', 'outbox'),
        ('platform_regime', 'processed_events'),
        ('policy_as_code', 'processed_events'),
        ('role_based_access_control', 'outbox'),
        ('role_based_access_control', 'processed_events'),
        ('self_service_provisioning', 'processed_events'),
        ('service_catalog', 'processed_events')
    ) AS s(sch, tbl)
    LOOP
        EXECUTE format('DROP POLICY IF EXISTS %I ON %I.%I', spec.tbl || '_platform_worker_only', spec.sch, spec.tbl);
        EXECUTE format('ALTER TABLE %I.%I DISABLE ROW LEVEL SECURITY', spec.sch, spec.tbl);
    END LOOP;
END $$;

DROP POLICY IF EXISTS do_runs_reaper_scan ON deployment_orchestrator.deployment_runs;
CREATE POLICY do_runs_reaper_scan ON deployment_orchestrator.deployment_runs
    FOR SELECT USING (current_setting('app.reaper_scan', true) = 'on');

DROP POLICY IF EXISTS do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome;
CREATE POLICY do_process_outcome_reaper_scan ON deployment_orchestrator.process_outcome
    FOR SELECT USING (current_setting('app.reaper_scan', true) = 'on');

CREATE OR REPLACE FUNCTION idp_shared.current_tenant_id() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$ SELECT current_setting('app.tenant_id')::uuid $$;

CREATE OR REPLACE FUNCTION idp_shared.current_tenant_text() RETURNS text
LANGUAGE plpgsql STABLE PARALLEL SAFE
SET search_path = pg_catalog, pg_temp
AS $$
DECLARE
    v_tenant text := current_setting('app.tenant_id');
BEGIN
    IF v_tenant IS NULL OR btrim(v_tenant) = '' THEN
        RAISE EXCEPTION 'tenant context missing: app.tenant_id is empty' USING ERRCODE = '22023';
    END IF;
    RETURN v_tenant;
END;
$$;

DROP FUNCTION IF EXISTS idp_shared.is_platform_worker();
