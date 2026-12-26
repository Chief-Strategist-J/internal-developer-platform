-- migration:      20261226140500
-- description:    revert: validate network checks on rollout_executions
-- author:         platform-core
-- date:           2026-12-26T14:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

SELECT 1;
