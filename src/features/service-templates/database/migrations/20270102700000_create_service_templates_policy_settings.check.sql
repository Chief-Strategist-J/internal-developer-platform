SELECT 'service_templates.policy_settings' AS missing_table
WHERE to_regclass('service_templates.policy_settings') IS NULL;
