SELECT t AS violation
FROM unnest(ARRAY['cluster_metadata']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'kubernetes_workload_provisioning' AND table_name = t
)
UNION ALL
SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'kubernetes_workload_provisioning' AND c.relname = 'cluster_metadata'
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
