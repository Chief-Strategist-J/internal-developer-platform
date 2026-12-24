-- migration:      20261224130300
-- description:    index the paged cross_env_flows list
-- author:         platform-core
-- date:           2026-12-24T13:03:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         CREATE INDEX CONCURRENTLY

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_cross_env_flows_page ON environment_management.cross_env_flows (created_at DESC, id DESC);
