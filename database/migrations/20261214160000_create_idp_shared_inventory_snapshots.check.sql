SELECT 'platform.inventory_snapshots lacks forced row level security' AS violation
FROM pg_class
WHERE oid = 'platform.inventory_snapshots'::regclass AND NOT (relrowsecurity AND relforcerowsecurity);
