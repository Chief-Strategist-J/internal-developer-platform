-- migration:      20261229100500 (down)
-- description:    drop Wave 2 triggers and newly added tenant_ref tables (forward-only for renamed constraints)

SET lock_timeout = '3s';
SET statement_timeout = '30s';

DO $$
DECLARE
    rec RECORD;
BEGIN
    FOR rec IN
        SELECT n.nspname, c.relname, tg.tgname
        FROM pg_trigger tg
        JOIN pg_class c ON c.oid = tg.tgrelid
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE tg.tgname IN ('trg_aa_idp_guard_immutable_identity', 'trg_ab_idp_bump_version', 'trg_ac_idp_touch_updated_at', 'trg_aa_idp_require_active_tenant')
    LOOP
        EXECUTE format('DROP TRIGGER IF EXISTS %I ON %I.%I', rec.tgname, rec.nspname, rec.relname);
    END LOOP;
END $$;

DROP TABLE IF EXISTS cost_allocation.tenant_ref CASCADE;
DROP TABLE IF EXISTS deployment_orchestrator.tenant_ref CASCADE;
DROP TABLE IF EXISTS deployment_strategies.tenant_ref CASCADE;
DROP TABLE IF EXISTS disaster_recovery.tenant_ref CASCADE;
DROP TABLE IF EXISTS environment_management.tenant_ref CASCADE;
DROP TABLE IF EXISTS gitops_reconciliation.tenant_ref CASCADE;
DROP TABLE IF EXISTS incident_management.tenant_ref CASCADE;
DROP TABLE IF EXISTS infrastructure_as_code.tenant_ref CASCADE;
DROP TABLE IF EXISTS kubernetes_workload_provisioning.tenant_ref CASCADE;
DROP TABLE IF EXISTS mesh.tenant_ref CASCADE;
DROP TABLE IF EXISTS platform_audit_trail.tenant_ref CASCADE;
DROP TABLE IF EXISTS platform_regime.tenant_ref CASCADE;
DROP TABLE IF EXISTS policy_as_code.tenant_ref CASCADE;
DROP TABLE IF EXISTS role_based_access_control.tenant_ref CASCADE;
DROP TABLE IF EXISTS routing.tenant_ref CASCADE;
DROP TABLE IF EXISTS secrets_management.tenant_ref CASCADE;
DROP TABLE IF EXISTS self_service_provisioning.tenant_ref CASCADE;
DROP TABLE IF EXISTS service_catalog.tenant_ref CASCADE;
