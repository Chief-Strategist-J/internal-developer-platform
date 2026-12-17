DROP POLICY IF EXISTS sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox
    FOR SELECT TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND dead_lettered_at IS NULL AND deleted_at IS NULL);
