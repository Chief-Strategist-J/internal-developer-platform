SELECT 'secrets_management.orphan_lease_resolutions missing forced RLS' AS violation
WHERE NOT EXISTS (
    SELECT 1
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'secrets_management'
      AND c.relname = 'orphan_lease_resolutions'
      AND c.relrowsecurity
      AND c.relforcerowsecurity
)
UNION ALL
SELECT 'svc_secrets_management has DELETE or TRUNCATE on orphan_lease_resolutions' AS violation
WHERE has_table_privilege('svc_secrets_management', 'secrets_management.orphan_lease_resolutions', 'DELETE')
   OR has_table_privilege('svc_secrets_management', 'secrets_management.orphan_lease_resolutions', 'TRUNCATE');
