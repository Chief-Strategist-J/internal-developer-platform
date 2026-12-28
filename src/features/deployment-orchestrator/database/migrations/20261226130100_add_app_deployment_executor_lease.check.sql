SELECT 'executor_lease_until' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'deployment_orchestrator' AND table_name = 'application_deployments' AND column_name = 'executor_lease_until'
);
