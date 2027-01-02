SELECT 'centralized_observability.check_defaults' AS missing_table
WHERE to_regclass('centralized_observability.check_defaults') IS NULL;
