SELECT t.name AS violation
FROM (VALUES ('access_requests'), ('access_settings'), ('access_grant_extensions')) AS t(name)
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'role_based_access_control' AND c.relname = t.name AND c.relrowsecurity AND c.relforcerowsecurity
);
