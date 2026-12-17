SELECT t AS missing_object
FROM unnest(ARRAY['registered_clusters']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'self_service_provisioning' AND table_name = t
);

SELECT c.relname AS rls_not_forced
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'self_service_provisioning' AND c.relname IN ('registered_clusters', 'outbox')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
