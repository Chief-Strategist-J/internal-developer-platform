-- migration:      20261224153300
-- description:    drop idx_slo_scorecards_period, a copy of the unique constraint index
-- author:         platform-core
-- date:           2026-12-24T15:33:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10min
-- recipe:         DROP INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10min';

DROP INDEX CONCURRENTLY IF EXISTS slo_management.idx_slo_scorecards_period;
