SELECT 'retention_settings' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'platform_audit_trail' AND c.relname = 'retention_settings' AND c.relrowsecurity AND c.relforcerowsecurity
);
