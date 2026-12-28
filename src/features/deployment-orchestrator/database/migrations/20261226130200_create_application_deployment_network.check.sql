SELECT 'application_deployment_network' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'deployment_orchestrator' AND c.relname = 'application_deployment_network' AND c.relforcerowsecurity
);
