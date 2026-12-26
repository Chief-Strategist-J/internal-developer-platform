SELECT 'do_app_deployments_executor_scan' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_policies
    WHERE schemaname = 'deployment_orchestrator' AND policyname = 'do_app_deployments_executor_scan'
);
