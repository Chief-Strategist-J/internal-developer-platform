SELECT 'routing.virtual_service_gateways missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.virtual_service_gateways') AND relforcerowsecurity
);
