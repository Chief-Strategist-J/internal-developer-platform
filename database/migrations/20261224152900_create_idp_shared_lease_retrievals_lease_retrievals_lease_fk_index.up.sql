-- migration:      20261224152900
-- description:    index the foreign key lease_retrievals_lease_fk
-- author:         platform-core
-- date:           2026-12-24T15:29:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_lease_retrievals_lease_fk ON secrets_management.lease_retrievals (lease_public_id);
