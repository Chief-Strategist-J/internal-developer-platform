SELECT 'routing.destination_rules missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.destination_rules') AND relforcerowsecurity
);
