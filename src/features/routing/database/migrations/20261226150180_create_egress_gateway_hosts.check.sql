SELECT 'routing.egress_gateway_hosts missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.egress_gateway_hosts') AND relforcerowsecurity
);
