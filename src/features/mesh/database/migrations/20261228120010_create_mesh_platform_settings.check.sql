SELECT 'mesh.platform_settings missing' AS violation
WHERE to_regclass('mesh.platform_settings') IS NULL;
