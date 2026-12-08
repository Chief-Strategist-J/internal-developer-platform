-- migration:      20261208130000
-- description:    revert outbox/processed_events tenant_id and policies from 20261208130000

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DROP POLICY IF EXISTS rb_processed_events_tenant_isolation ON automated_rollback.processed_events;
DROP POLICY IF EXISTS rb_outbox_tenant_isolation ON automated_rollback.outbox;
DROP POLICY IF EXISTS rb_tenant_ref_isolation ON automated_rollback.tenant_ref;
ALTER TABLE automated_rollback.processed_events NO FORCE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.processed_events DISABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.outbox NO FORCE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.outbox DISABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.tenant_ref NO FORCE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.tenant_ref DISABLE ROW LEVEL SECURITY;
DROP TRIGGER IF EXISTS trg_rb_events_immutable ON automated_rollback.rollback_events;
CREATE TRIGGER trg_rb_events_immutable
    BEFORE UPDATE ON automated_rollback.rollback_events
    FOR EACH ROW EXECUTE FUNCTION automated_rollback.forbid_immutable_columns();
DROP FUNCTION IF EXISTS automated_rollback.forbid_immutable_rollback_event_columns();
ALTER TABLE automated_rollback.processed_events DROP COLUMN IF EXISTS tenant_id;
ALTER TABLE automated_rollback.outbox DROP COLUMN IF EXISTS tenant_id;
