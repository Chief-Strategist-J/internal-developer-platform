SELECT 'application_health_checks_platform_read' AS missing_policy
WHERE NOT EXISTS (
    SELECT 1 FROM pg_policies
    WHERE schemaname = 'server_deployment' AND tablename = 'application_health_checks' AND policyname = 'application_health_checks_platform_read'
);
