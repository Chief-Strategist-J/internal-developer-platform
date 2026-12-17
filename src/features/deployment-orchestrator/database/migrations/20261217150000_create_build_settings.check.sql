SELECT t AS missing_object
FROM unnest(ARRAY['build_settings']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'deployment_orchestrator' AND table_name = t
);

SELECT c.relname AS rls_not_forced
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'deployment_orchestrator' AND c.relname = 'build_settings'
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
