SELECT 'cost_allocation.outbox missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'cost_allocation'
      AND c.relname = 'outbox'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'svc_cost_allocation has DELETE or TRUNCATE on cost_allocation.outbox' AS violation
WHERE has_table_privilege('svc_cost_allocation', 'cost_allocation.outbox', 'DELETE')
   OR has_table_privilege('svc_cost_allocation', 'cost_allocation.outbox', 'TRUNCATE');
