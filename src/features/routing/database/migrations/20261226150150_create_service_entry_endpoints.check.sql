SELECT 'routing.service_entry_endpoints missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.service_entry_endpoints') AND relforcerowsecurity
);
