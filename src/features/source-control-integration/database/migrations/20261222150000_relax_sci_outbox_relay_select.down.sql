DROP POLICY IF EXISTS sci_outbox_relay_select ON source_control_integration.source_control_outbox;
CREATE POLICY sci_outbox_relay_select ON source_control_integration.source_control_outbox
    FOR SELECT TO svc_source_control_integration_relay
    USING (published_at IS NULL AND deleted_at IS NULL);
