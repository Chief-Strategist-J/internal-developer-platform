-- migration:      20261229100300
-- description:    hide unconfirmed changes from the apply runner again
-- author:         platform-core
-- date:           2026-12-29T10:03:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

SELECT idp_shared.apply_tenant_isolation('routing.network_changes'::regclass, ARRAY['svc_routing']::name[], 'tenant_id', true);

DROP POLICY IF EXISTS network_changes_runner ON routing.network_changes;
CREATE POLICY network_changes_runner ON routing.network_changes FOR ALL TO svc_routing
    USING (current_setting('app.routing_runner', true) = 'on' AND state IN ('AWAITING_APPROVAL', 'APPROVED', 'COMMITTING', 'AWAITING_SYNC', 'VERIFYING'))
    WITH CHECK (current_setting('app.routing_runner', true) = 'on');
