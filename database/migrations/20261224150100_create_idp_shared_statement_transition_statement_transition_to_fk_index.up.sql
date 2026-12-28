-- migration:      20261224150100
-- description:    index the foreign key statement_transition_to_fk
-- author:         platform-core
-- date:           2026-12-24T15:01:00Z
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

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_statement_transition_to_fk ON cost_allocation.statement_transition (to_state);
