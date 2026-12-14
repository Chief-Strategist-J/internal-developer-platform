SET lock_timeout = '3s';
SET statement_timeout = '10s';

DROP POLICY IF EXISTS sci_webhook_inbox_relay_update ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_update ON source_control_integration.webhook_inbox
    FOR UPDATE TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND deleted_at IS NULL)
    WITH CHECK (processed_at IS NOT NULL OR attempts > 0);

DROP POLICY IF EXISTS sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox;
CREATE POLICY sci_webhook_inbox_relay_select ON source_control_integration.webhook_inbox
    FOR SELECT TO svc_source_control_integration_relay
    USING (processed_at IS NULL AND deleted_at IS NULL);

DROP INDEX IF EXISTS source_control_integration.idx_sci_webhook_inbox_dlq;
ALTER TABLE source_control_integration.webhook_inbox
    DROP COLUMN IF EXISTS traceparent,
    DROP COLUMN IF EXISTS last_error,
    DROP COLUMN IF EXISTS dead_lettered_at;

DROP TABLE IF EXISTS source_control_integration.execution_logs;
DROP TABLE IF EXISTS source_control_integration.execution_jobs;
DROP TABLE IF EXISTS source_control_integration.local_workspaces;

DROP FUNCTION IF EXISTS source_control_integration.execution_jobs_guard_update();
DROP FUNCTION IF EXISTS source_control_integration.local_workspaces_guard_update();
