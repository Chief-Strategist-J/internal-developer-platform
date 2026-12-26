-- migration:      20261226150230
-- description:    drop the transition table and trigger
-- author:         platform-core
-- date:           2026-12-26T15:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (new object)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP TRIGGER IF EXISTS network_changes_transition_trg ON routing.network_changes;
DROP FUNCTION IF EXISTS routing.enforce_change_transition();
DROP TABLE IF EXISTS routing.network_change_transitions;
