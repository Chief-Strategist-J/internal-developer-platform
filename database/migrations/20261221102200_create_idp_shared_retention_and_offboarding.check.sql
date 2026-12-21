SELECT 'platform.legal_holds lacks forced row level security' AS violation
FROM pg_class
WHERE oid = 'platform.legal_holds'::regclass AND NOT (relrowsecurity AND relforcerowsecurity)
UNION ALL
SELECT 'platform.tenant_offboarding_events lacks forced row level security' AS violation
FROM pg_class
WHERE oid = 'platform.tenant_offboarding_events'::regclass AND NOT (relrowsecurity AND relforcerowsecurity);
