SELECT 'mesh.outbox missing' AS violation
WHERE to_regclass('mesh.outbox') IS NULL;
