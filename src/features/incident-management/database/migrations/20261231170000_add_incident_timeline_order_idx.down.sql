-- migration:      20261231170000
-- description:    revert: index the incident timeline read
-- author:         platform-core
-- date:           2026-12-31T17:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP INDEX CONCURRENTLY IF EXISTS incident_management.idx_incident_timeline_order;
