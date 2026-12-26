SELECT 'routing.gateway_server_hosts missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.gateway_server_hosts') AND relforcerowsecurity
);
