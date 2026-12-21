SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'environment_management'
  AND c.relname IN ('environments', 'ephemeral_previews', 'cross_env_flows', 'promotions', 'access_requests', 'operation_ledger', 'outbox')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
