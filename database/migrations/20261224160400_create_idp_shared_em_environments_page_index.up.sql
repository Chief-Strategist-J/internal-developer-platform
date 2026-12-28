-- migration:      20261224160400
-- description:    index for the em environments page query
-- author:         platform-core
-- date:           2026-12-24T16:04:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_em_environments_page ON environment_management.environments (created_at DESC, env_uid DESC);
