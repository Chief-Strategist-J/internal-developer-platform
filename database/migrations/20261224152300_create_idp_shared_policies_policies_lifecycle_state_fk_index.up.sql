-- migration:      20261224152300
-- description:    index the foreign key policies_lifecycle_state_fk
-- author:         platform-core
-- date:           2026-12-24T15:23:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_policies_lifecycle_state_fk ON policy_as_code.policies (lifecycle_state);
