SELECT 'workload_lifecycle_states is missing ' || code AS violation
FROM (VALUES ('DECOMMISSIONING'), ('DECOMMISSIONED')) AS want(code)
WHERE NOT EXISTS (SELECT 1 FROM kubernetes_workload_provisioning.workload_lifecycle_states s WHERE s.code = want.code);
