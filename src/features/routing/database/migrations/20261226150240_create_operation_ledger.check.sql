SELECT 'routing.operation_ledger missing or RLS not forced' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_class WHERE oid = to_regclass('routing.operation_ledger') AND relforcerowsecurity
);
