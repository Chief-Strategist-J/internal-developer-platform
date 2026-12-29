-- migration:      20261229100200
-- description:    let an unconfirmed network change fail after its timeout
-- author:         platform-core
-- date:           2026-12-29T10:02:00Z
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
    ('PENDING_CONFIRMATION', 'FAILED')
ON CONFLICT DO NOTHING;
