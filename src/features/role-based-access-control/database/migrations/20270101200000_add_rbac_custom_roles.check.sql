SELECT 'rbac_roles' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'role_based_access_control' AND c.relname = 'rbac_roles' AND c.relrowsecurity AND c.relforcerowsecurity
);
