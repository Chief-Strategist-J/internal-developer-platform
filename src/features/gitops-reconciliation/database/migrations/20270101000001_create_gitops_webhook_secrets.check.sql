SELECT 'gitops_reconciliation.webhook_secrets missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'gitops_reconciliation'
      AND c.relname = 'webhook_secrets'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'svc_gitops_reconciliation has DELETE or TRUNCATE on webhook_secrets' AS violation
WHERE has_table_privilege('svc_gitops_reconciliation', 'gitops_reconciliation.webhook_secrets', 'DELETE')
   OR has_table_privilege('svc_gitops_reconciliation', 'gitops_reconciliation.webhook_secrets', 'TRUNCATE');
