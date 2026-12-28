SELECT 'routing.subset_labels missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.subset_labels') AND relforcerowsecurity
);
