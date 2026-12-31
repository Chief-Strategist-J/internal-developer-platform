SELECT 'enrollment_tokens' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'server_deployment' AND c.relname = 'enrollment_tokens' AND c.relrowsecurity AND c.relforcerowsecurity
);
