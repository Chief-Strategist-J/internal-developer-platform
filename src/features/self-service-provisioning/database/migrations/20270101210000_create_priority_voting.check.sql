SELECT t AS violation
FROM unnest(ARRAY['voting_rounds', 'voting_items', 'votes']) AS t
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.tables
    WHERE table_schema = 'self_service_provisioning' AND table_name = t
)
UNION ALL
SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'self_service_provisioning' AND c.relname IN ('voting_rounds', 'voting_items', 'votes')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
