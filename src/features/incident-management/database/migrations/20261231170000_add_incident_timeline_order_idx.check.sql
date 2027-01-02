SELECT 'idx_incident_timeline_order missing or invalid' AS violation
WHERE NOT EXISTS (
    SELECT 1 FROM pg_index WHERE indexrelid = to_regclass('incident_management.idx_incident_timeline_order') AND indisvalid
);
