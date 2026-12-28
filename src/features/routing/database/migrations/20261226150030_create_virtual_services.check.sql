SELECT 'routing.virtual_services missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.virtual_services') AND relforcerowsecurity
);
