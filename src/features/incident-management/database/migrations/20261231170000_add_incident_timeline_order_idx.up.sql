-- migration:      20261231170000
-- description:    index the incident timeline read
-- author:         platform-core
-- date:           2026-12-31T17:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_incident_timeline_order ON incident_management.incident_timeline (tenant_id, incident_id, occurred_at);
