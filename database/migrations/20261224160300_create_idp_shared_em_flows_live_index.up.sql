-- migration:      20261224160300
-- description:    index for the em flows live query
-- author:         platform-core
-- date:           2026-12-24T16:03:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10min
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10min';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_em_flows_live ON environment_management.cross_env_flows (state) WHERE state IN ('ACTIVE', 'EXPIRING_WARNED');
