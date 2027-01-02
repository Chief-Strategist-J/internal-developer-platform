SELECT 'incident_management.incidents.source' AS missing_column
WHERE NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'incident_management' AND table_name = 'incidents' AND column_name = 'source'
);
