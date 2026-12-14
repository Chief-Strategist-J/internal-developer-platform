SELECT 'secrets_management.lease_retrievals' AS missing_table
WHERE to_regclass('secrets_management.lease_retrievals') IS NULL;
