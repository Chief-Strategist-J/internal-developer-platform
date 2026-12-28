-- migration:      20261226150280
-- description:    revert: let the apply runner claim in-flight changes and expire approved ones
-- author:         platform-core
-- date:           2026-12-28T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS network_changes_runner ON routing.network_changes;
DELETE FROM routing.network_change_transitions WHERE from_state = 'APPROVED' AND to_state = 'EXPIRED';
