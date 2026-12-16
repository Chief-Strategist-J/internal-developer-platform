-- migration:      20261209140000
-- description:    strict tenant RLS (no empty-tenant bypass), single GUC app.current_tenant_id, explicit platform scope, FORCE RLS, tenant_ref non-empty checks
-- author:         platform-core
-- date:           2026-12-09T14:00:00Z
-- reversible:     NO (forward-only: security hardening is never relaxed)
-- lock_risk:      LOW
-- rows_affected:  0 (policies and constraints only; legacy empty-tenant rows are kept and become invisible to tenants)
-- reason:         close cross-tenant read/write: policies allowed app.current_tenant = '' and the pool role bypassed RLS
-- entity:         environment_management
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         RLS | CONSTRAINT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
DECLARE
    spec RECORD;
    guc  CONSTANT TEXT := 'NULLIF(current_setting(''app.current_tenant_id'', true), '''')';
    plat CONSTANT TEXT := 'current_setting(''app.statement_scope'', true) = ''platform''';
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('environments',                  'tenant_ref', 'em_environments_tenant_isolation'),
        ('ephemeral_previews',            'tenant_ref', 'em_previews_tenant_isolation'),
        ('cross_env_flows',               'tenant_ref', 'em_flows_tenant_isolation'),
        ('promotions',                    'tenant_ref', 'em_promotions_tenant_isolation'),
        ('access_requests',               'tenant_ref', 'em_access_tenant_isolation'),
        ('operation_ledger',              'tenant_ref', 'em_op_ledger_tenant_isolation'),
        ('outbox',                        'tenant_ref', 'em_outbox_tenant_isolation'),
        ('tenant_projects',               'tenant_id',  'em_projects_tenant_isolation'),
        ('project_onboarding_transitions','tenant_id',  'em_trans_tenant_isolation'),
        ('cidr_allocations',              'tenant_id',  'em_cidr_allocations_tenant_isolation')
    ) AS t(tbl, col, pol)
    LOOP
        EXECUTE format('ALTER TABLE environment_management.%I ENABLE ROW LEVEL SECURITY', spec.tbl);
        EXECUTE format('ALTER TABLE environment_management.%I FORCE ROW LEVEL SECURITY', spec.tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON environment_management.%I', spec.pol, spec.tbl);
        EXECUTE format(
            'CREATE POLICY %I ON environment_management.%I USING (%I = %s OR %s) WITH CHECK (%I = %s OR %s)',
            spec.pol, spec.tbl, spec.col, guc, plat, spec.col, guc, plat);
    END LOOP;
END
$$;

ALTER TABLE environment_management.processed_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.processed_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS em_processed_events_platform_only ON environment_management.processed_events;
CREATE POLICY em_processed_events_platform_only ON environment_management.processed_events
    USING (current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (current_setting('app.statement_scope', true) = 'platform');

DO $$
DECLARE
    spec RECORD;
BEGIN
    FOR spec IN SELECT * FROM (VALUES
        ('environments',      'em_environments_tenant_ref_ck',  TRUE),
        ('ephemeral_previews','em_previews_tenant_ref_ck',      TRUE),
        ('promotions',        'em_promotions_tenant_ref_ck',    TRUE),
        ('operation_ledger',  'em_op_ledger_tenant_ref_ck',     TRUE),
        ('outbox',            'em_outbox_tenant_ref_ck',        TRUE),
        ('cross_env_flows',   'em_flows_tenant_ref_ck',         FALSE),
        ('access_requests',   'em_access_requests_tenant_ref_ck', FALSE)
    ) AS t(tbl, cname, validate)
    LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = spec.cname) THEN
            EXECUTE format('ALTER TABLE environment_management.%I ADD CONSTRAINT %I CHECK (tenant_ref <> '''') NOT VALID', spec.tbl, spec.cname);
        END IF;
        IF spec.validate THEN
            EXECUTE format('ALTER TABLE environment_management.%I VALIDATE CONSTRAINT %I', spec.tbl, spec.cname);
        END IF;
    END LOOP;
END
$$;

GRANT USAGE ON SCHEMA environment_management TO svc_environment_management;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA environment_management TO svc_environment_management;
