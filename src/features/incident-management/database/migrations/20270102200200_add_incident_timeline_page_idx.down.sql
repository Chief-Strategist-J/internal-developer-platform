-- migration:      20270102200200
-- description:    revert: index the seven day paging count (BR-ONC-03)
-- author:         platform-core
-- date:           2027-01-02T22:00:00Z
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

DROP INDEX CONCURRENTLY IF EXISTS incident_management.idx_incident_timeline_pages;
