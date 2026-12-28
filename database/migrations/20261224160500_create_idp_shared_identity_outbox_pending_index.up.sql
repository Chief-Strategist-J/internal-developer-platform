-- migration:      20261224160500
-- description:    index for the identity outbox pending query
-- author:         platform-core
-- date:           2026-12-24T16:05:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_identity_outbox_pending ON identity_integration.identity_outbox (attempts, created_at, id) WHERE published = FALSE;
