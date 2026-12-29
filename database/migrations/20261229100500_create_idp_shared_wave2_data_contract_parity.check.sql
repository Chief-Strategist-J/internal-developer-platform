-- check: 20261229100500
DO $$
DECLARE
    v_unnamed int;
    v_missing_ref int;
BEGIN
    SELECT COUNT(*) INTO v_unnamed
    FROM pg_constraint c
    JOIN pg_class r ON r.oid = c.conrelid
    JOIN pg_namespace n ON n.oid = r.relnamespace
    WHERE n.nspname IN ('automated_rollback', 'cost_allocation', 'deployment_orchestrator', 'deployment_strategies', 'disaster_recovery', 'environment_management', 'gitops_reconciliation', 'identity_integration', 'image_security', 'incident_management', 'infrastructure_as_code', 'kubernetes_workload_provisioning', 'mesh', 'platform', 'platform_audit_trail', 'platform_regime', 'policy_as_code', 'role_based_access_control', 'routing', 'secrets_management', 'self_service_provisioning', 'service_catalog', 'service_templates', 'slo_management', 'source_control_integration')
      AND r.relkind IN ('r', 'p')
      AND r.relispartition = false
      AND c.contype IN ('c', 'f')
      AND (c.conname ~ '_check[0-9]*$' OR c.conname ~ '_fkey[0-9]*$');
    IF v_unnamed > 0 THEN
        RAISE EXCEPTION 'DC-50 check failed: % unnamed CHECK/FK constraints remain', v_unnamed;
    END IF;

    SELECT COUNT(*) INTO v_missing_ref
    FROM (VALUES ('automated_rollback'), ('cost_allocation'), ('deployment_orchestrator'), ('deployment_strategies'), ('disaster_recovery'), ('environment_management'), ('gitops_reconciliation'), ('identity_integration'), ('image_security'), ('incident_management'), ('infrastructure_as_code'), ('kubernetes_workload_provisioning'), ('mesh'), ('platform_audit_trail'), ('platform_regime'), ('policy_as_code'), ('role_based_access_control'), ('routing'), ('secrets_management'), ('self_service_provisioning'), ('service_catalog'), ('service_templates'), ('slo_management'), ('source_control_integration')) AS s(sch)
    WHERE to_regclass(s.sch || '.tenant_ref') IS NULL;
    IF v_missing_ref > 0 THEN
        RAISE EXCEPTION 'DC-71 check failed: % feature schemas missing tenant_ref', v_missing_ref;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_proc p
        JOIN pg_namespace n ON n.oid = p.pronamespace
        WHERE n.nspname = 'platform' AND p.proname = 'offboard_tenant'
          AND NOT ('search_path=pg_catalog, platform, pg_temp' = ANY(COALESCE(p.proconfig, ARRAY[]::text[])))
    ) THEN
        RAISE EXCEPTION 'platform.offboard_tenant missing pinned search_path';
    END IF;
END $$;
