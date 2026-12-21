SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'self_service_provisioning'
  AND c.relname IN ('provisioning_intents', 'provisioning_reservations', 'provisioning_approvals', 'retention_decisions')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
