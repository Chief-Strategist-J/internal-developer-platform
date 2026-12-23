SELECT 'missing FORCE RLS on applications' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'deployment_orchestrator' AND c.relname = 'applications'
      AND c.relrowsecurity AND c.relforcerowsecurity
)
UNION ALL
SELECT 'do_app_deployments_app_fk missing ON DELETE RESTRICT' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_constraint
    WHERE conname = 'do_app_deployments_app_fk'
      AND conrelid = 'deployment_orchestrator.application_deployments'::regclass
      AND confdeltype = 'r'
      AND convalidated
);
