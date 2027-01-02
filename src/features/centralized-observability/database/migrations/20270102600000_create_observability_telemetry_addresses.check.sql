SELECT 'centralized_observability.telemetry_addresses' AS missing_table
WHERE to_regclass('centralized_observability.telemetry_addresses') IS NULL;
