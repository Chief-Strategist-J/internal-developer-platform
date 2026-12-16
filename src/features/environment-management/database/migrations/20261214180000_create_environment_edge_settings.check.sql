SELECT 'environment_management.edge_settings lacks forced row level security' AS violation
FROM pg_class
WHERE oid = 'environment_management.edge_settings'::regclass AND NOT (relrowsecurity AND relforcerowsecurity);
