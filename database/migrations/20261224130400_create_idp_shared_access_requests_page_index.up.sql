-- migration:      20261224130400
-- description:    index the paged access_requests list
-- author:         platform-core
-- date:           2026-12-24T13:04:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_access_requests_page ON environment_management.access_requests (env_uid, created_at DESC, id DESC);
