SELECT c.relnamespace::regnamespace::text || '.' || c.relname || ' lacks forced row level security' AS violation
FROM pg_class c
WHERE c.oid IN (
    'role_based_access_control.rbac_user_bindings'::regclass,
    'role_based_access_control.access_grants'::regclass,
    'role_based_access_control.rbac_audit_outbox'::regclass,
    'self_service_provisioning.dns_cooldowns'::regclass,
    'self_service_provisioning.saga_locks'::regclass,
    'self_service_provisioning.tenant_capacity_ceilings'::regclass,
    'gitops_reconciliation.gitops_reconciliations'::regclass,
    'kubernetes_workload_provisioning.workload_provisions'::regclass,
    'policy_as_code.policies'::regclass,
    'platform_regime.platform_regime_policies'::regclass,
    'service_catalog.service_descriptors'::regclass,
    'cost_allocation.allocation_runs'::regclass
) AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
