-- migration:      20261228140000
-- description:    let an unconfirmed network change continue once its commit is confirmed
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

INSERT INTO routing.network_change_transitions (from_state, to_state) VALUES
    ('PENDING_CONFIRMATION', 'AWAITING_SYNC')
ON CONFLICT DO NOTHING;
