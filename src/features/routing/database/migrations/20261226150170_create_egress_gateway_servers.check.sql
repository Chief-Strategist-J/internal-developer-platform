SELECT 'routing.egress_gateway_servers missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.egress_gateway_servers') AND relforcerowsecurity
);
