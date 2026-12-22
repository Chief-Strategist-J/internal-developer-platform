-- migration:      20261222150000
-- description:    let the relay role see a source_control_outbox row after it is marked published, so the relay UPDATE passes the SELECT policy check on the new row
-- author:         platform-core
-- date:           2026-12-22T15:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (policy replacement only)
-- replica_impact: NONE (catalog change only)
-- compatibility:  BACKWARD_COMPATIBLE (n_minus_1 safe)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         POLICY | FORCE RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE source_control_integration.source_control_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE source_control_integration.source_control_outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS sci_outbox_relay_select ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_relay_select ON source_control_integration.source_control_outbox
    FOR SELECT TO svc_source_control_integration_relay
    USING (deleted_at IS NULL);
