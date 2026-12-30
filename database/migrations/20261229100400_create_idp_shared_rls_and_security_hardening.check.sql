SELECT c.relnamespace::regnamespace::text || '.' || c.relname || ' lacks forced row level security' AS violation
FROM pg_class c
WHERE c.oid IN (
    'service_catalog.outbox'::regclass,
    'identity_integration.tenant_ref'::regclass,
    'image_security.tenant_ref'::regclass,
    'deployment_strategies.outbox'::regclass,
    'deployment_strategies.processed_events'::regclass,
    'disaster_recovery.outbox'::regclass,
    'disaster_recovery.processed_events'::regclass,
    'gitops_reconciliation.outbox'::regclass,
    'gitops_reconciliation.processed_events'::regclass,
    'kubernetes_workload_provisioning.outbox'::regclass,
    'kubernetes_workload_provisioning.processed_events'::regclass,
    'platform_regime.outbox'::regclass,
    'platform_regime.processed_events'::regclass,
    'policy_as_code.processed_events'::regclass,
    'role_based_access_control.outbox'::regclass,
    'role_based_access_control.processed_events'::regclass,
    'self_service_provisioning.processed_events'::regclass,
    'service_catalog.processed_events'::regclass
) AND NOT (c.relrowsecurity AND c.relforcerowsecurity)
UNION ALL
SELECT schemaname || '.' || tablename || '.' || policyname || ' still uses silent missing_ok=true tenant setting' AS violation
FROM pg_policies
WHERE coalesce(qual, '') ~ 'current_setting\(''app\.(current_tenant_id|tenant_id|current_tenant)''[^)]*,\s*true'
   OR coalesce(with_check, '') ~ 'current_setting\(''app\.(current_tenant_id|tenant_id|current_tenant)''[^)]*,\s*true'
UNION ALL
SELECT schemaname || '.' || tablename || '.' || policyname || ' allows cross-tenant setting without svc_platform_worker check' AS violation
FROM pg_policies
WHERE (
    coalesce(qual, '') ~ 'app\.(reaper_scan|routing_runner|statement_scope)'
    OR coalesce(with_check, '') ~ 'app\.(reaper_scan|routing_runner|statement_scope)'
)
AND NOT (
    (coalesce(qual, '') LIKE '%svc_platform_worker%' OR coalesce(qual, '') LIKE '%is_platform_worker%')
    AND (coalesce(with_check, '') = '' OR coalesce(with_check, '') LIKE '%svc_platform_worker%' OR coalesce(with_check, '') LIKE '%is_platform_worker%')
)
UNION ALL
SELECT p.proname || ' SECURITY DEFINER search_path includes public' AS violation
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname = 'platform'
  AND p.prosecdef
  AND array_to_string(p.proconfig, ',') ILIKE '%public%'
UNION ALL
SELECT n.nspname || '.' || cls.relname || '.' || c.conname || ' still uses ON DELETE CASCADE' AS violation
FROM pg_constraint c
JOIN pg_class cls ON cls.oid = c.conrelid
JOIN pg_namespace n ON n.oid = cls.relnamespace
WHERE c.contype = 'f'
  AND c.confdeltype = 'c'
  AND (
      (n.nspname = 'role_based_access_control' AND cls.relname = 'rbac_user_bindings')
      OR (n.nspname = 'image_security' AND cls.relname = 'image_scan_transitions')
      OR (n.nspname = 'environment_management' AND cls.relname = 'project_onboarding_transitions')
  );
