SELECT 'routing.route_matches missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.route_matches') AND relforcerowsecurity
);
