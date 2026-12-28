-- migration:      20261226150280
-- description:    let the apply runner claim in-flight changes and expire approved ones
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
CREATE POLICY network_changes_runner ON routing.network_changes FOR ALL TO svc_routing
    USING (current_setting('app.routing_runner', true) = 'on' AND state IN ('AWAITING_APPROVAL', 'APPROVED', 'COMMITTING', 'AWAITING_SYNC', 'VERIFYING'))
    WITH CHECK (current_setting('app.routing_runner', true) = 'on');

INSERT INTO routing.network_change_transitions (from_state, to_state) VALUES ('APPROVED', 'EXPIRED') ON CONFLICT DO NOTHING;
