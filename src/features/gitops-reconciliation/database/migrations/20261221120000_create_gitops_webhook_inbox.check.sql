SELECT 'gitops_reconciliation.webhook_inbox missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'gitops_reconciliation'
      AND c.relname = 'webhook_inbox'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'svc_gitops_reconciliation has DELETE or TRUNCATE on webhook_inbox' AS violation
WHERE has_table_privilege('svc_gitops_reconciliation', 'gitops_reconciliation.webhook_inbox', 'DELETE')
   OR has_table_privilege('svc_gitops_reconciliation', 'gitops_reconciliation.webhook_inbox', 'TRUNCATE');
