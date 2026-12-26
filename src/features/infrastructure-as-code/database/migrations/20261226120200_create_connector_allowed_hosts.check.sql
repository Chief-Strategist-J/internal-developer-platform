SELECT 'connector_allowed_hosts missing' AS violation
WHERE to_regclass('infrastructure_as_code.connector_allowed_hosts') IS NULL;
