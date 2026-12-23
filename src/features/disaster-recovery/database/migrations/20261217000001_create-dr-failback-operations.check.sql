SELECT t AS violation
FROM unnest(ARRAY['dr_failback_operations']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'disaster_recovery' AND table_name = t
)
UNION ALL
SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'disaster_recovery' AND c.relname = 'dr_failback_operations'
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
