SELECT 'capacity_limits must force row level security' AS violation
WHERE NOT EXISTS (SELECT 1 FROM pg_class WHERE oid = to_regclass('kubernetes_workload_provisioning.capacity_limits') AND relrowsecurity AND relforcerowsecurity);
