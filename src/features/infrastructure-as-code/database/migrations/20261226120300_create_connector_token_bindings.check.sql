SELECT 'connector_token_bindings missing' AS violation
WHERE to_regclass('infrastructure_as_code.connector_token_bindings') IS NULL;
