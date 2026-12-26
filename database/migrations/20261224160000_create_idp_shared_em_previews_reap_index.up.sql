-- migration:      20261224160000
-- description:    index for the em previews reap query
-- author:         platform-core
-- date:           2026-12-24T16:00:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_em_previews_reap ON environment_management.ephemeral_previews (reap_at) WHERE state <> 'RETIRED';
