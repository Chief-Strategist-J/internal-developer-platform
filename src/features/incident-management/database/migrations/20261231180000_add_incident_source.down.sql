ALTER TABLE incident_management.incidents DROP CONSTRAINT IF EXISTS incidents_source_ck;
ALTER TABLE incident_management.incidents DROP COLUMN IF EXISTS source;
