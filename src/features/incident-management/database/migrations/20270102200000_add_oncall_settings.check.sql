SELECT 'incident_management.oncall_settings' AS missing_table
WHERE to_regclass('incident_management.oncall_settings') IS NULL;
