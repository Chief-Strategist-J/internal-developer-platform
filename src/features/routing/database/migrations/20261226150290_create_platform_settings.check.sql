SELECT 'routing.platform_settings missing' AS violation
WHERE to_regclass('routing.platform_settings') IS NULL;
