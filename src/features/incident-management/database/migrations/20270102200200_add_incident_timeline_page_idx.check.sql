SELECT 'incident_management.idx_incident_timeline_pages' AS missing_index
WHERE to_regclass('incident_management.idx_incident_timeline_pages') IS NULL;
