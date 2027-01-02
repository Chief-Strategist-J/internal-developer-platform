SELECT 'incident_management.oncall_shifts' AS missing_table
WHERE to_regclass('incident_management.oncall_shifts') IS NULL;
