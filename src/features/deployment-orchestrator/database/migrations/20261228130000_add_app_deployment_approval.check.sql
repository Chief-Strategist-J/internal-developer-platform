SELECT 'deployment approval columns missing' AS violation
WHERE (SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = 'deployment_orchestrator' AND table_name = 'application_deployments' AND column_name IN ('approval_decided_by', 'approval_decided_at')) <> 2;
