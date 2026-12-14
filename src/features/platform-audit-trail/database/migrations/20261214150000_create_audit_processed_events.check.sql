SELECT 'platform_audit_trail.processed_events' AS missing_object
WHERE to_regclass('platform_audit_trail.processed_events') IS NULL;
