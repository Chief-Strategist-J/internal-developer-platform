-- migration:      20261226140600
-- description:    revert: create append-only rollout events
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

DROP TABLE IF EXISTS deployment_strategies.rollout_events;
DROP FUNCTION IF EXISTS deployment_strategies.forbid_rollout_event_change();
