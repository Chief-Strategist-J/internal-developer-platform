-- migration:      20261231180000
-- description:    add incidents.source so manually created incidents are marked
-- author:         platform-core
-- date:           2026-12-31T18:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (ADD COLUMN with constant default, constraint validated separately)
-- replica_impact: NONE (catalog only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         COLUMN | CHECK

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE incident_management.incidents ADD COLUMN IF NOT EXISTS source VARCHAR(16) NOT NULL DEFAULT 'alertmanager';

ALTER TABLE incident_management.incidents DROP CONSTRAINT IF EXISTS incidents_source_ck;
ALTER TABLE incident_management.incidents ADD CONSTRAINT incidents_source_ck CHECK (source IN ('alertmanager', 'manual')) NOT VALID;
ALTER TABLE incident_management.incidents VALIDATE CONSTRAINT incidents_source_ck;
