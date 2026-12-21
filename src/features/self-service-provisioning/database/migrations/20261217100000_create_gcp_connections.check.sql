SELECT t AS violation
FROM unnest(ARRAY['gcp_connections']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'self_service_provisioning' AND table_name = t
)
UNION ALL
SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'self_service_provisioning' AND c.relname = 'gcp_connections'
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
