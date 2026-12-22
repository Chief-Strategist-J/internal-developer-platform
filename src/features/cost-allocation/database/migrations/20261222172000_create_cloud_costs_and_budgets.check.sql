SELECT c.relname AS violation
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'cost_allocation'
  AND c.relname IN ('cloud_cost_records', 'cloud_budgets')
  AND NOT (c.relrowsecurity AND c.relforcerowsecurity);
