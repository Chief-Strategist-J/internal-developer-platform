-- migration:      20261228140000
-- description:    remove the unconfirmed network change exit
-- author:         platform-core
-- date:           2026-12-28T14:00:00Z
-- reversible:     YES
-- lock_impact:    NONE (one reference row)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DELETE FROM routing.network_change_transitions WHERE from_state = 'PENDING_CONFIRMATION' AND to_state = 'AWAITING_SYNC';
