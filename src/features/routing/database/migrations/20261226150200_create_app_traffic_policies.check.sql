SELECT 'routing.app_traffic_policies missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.app_traffic_policies') AND relforcerowsecurity
);
