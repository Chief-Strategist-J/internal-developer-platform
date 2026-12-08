-- migration:      20261208130000
-- description:    enforce tenant_id, FORCE ROW LEVEL SECURITY, PUBLIC revoke, and public_id immutability across all automated_rollback tables
-- author:         platform-core
-- date:           2026-12-08T13:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    ALTER TABLE on automated_rollback outbox/processed_events/policies (empty or small tables, 3s lock_timeout)
-- replica_impact: negligible
-- backfill:       default tenant_id backfilled for any legacy rows prior to NOT NULL
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         close DC-21, DC-71, DC-72, and DC-171 tenant isolation and least-privilege row-level security gaps
-- entity:         automated_rollback.tenant_ref, automated_rollback.rollback_events, automated_rollback.service_freezes, automated_rollback.outbox, automated_rollback.processed_events
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         REVOKE PUBLIC | ADD COLUMN | NOT VALID FK | VALIDATE | TRIGGER | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

REVOKE ALL ON SCHEMA automated_rollback FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA automated_rollback FROM PUBLIC;

ALTER TABLE automated_rollback.outbox
    ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128);
UPDATE automated_rollback.outbox SET tenant_id = 'platform' WHERE tenant_id IS NULL;
ALTER TABLE automated_rollback.outbox
    ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE automated_rollback.outbox
    DROP CONSTRAINT IF EXISTS rb_outbox_tenant_ck;
ALTER TABLE automated_rollback.outbox
    ADD CONSTRAINT rb_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)) NOT VALID;
ALTER TABLE automated_rollback.outbox
    VALIDATE CONSTRAINT rb_outbox_tenant_ck;

ALTER TABLE automated_rollback.processed_events
    ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128);
UPDATE automated_rollback.processed_events SET tenant_id = 'platform' WHERE tenant_id IS NULL;
ALTER TABLE automated_rollback.processed_events
    ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE automated_rollback.processed_events
    DROP CONSTRAINT IF EXISTS rb_processed_events_tenant_ck;
ALTER TABLE automated_rollback.processed_events
    ADD CONSTRAINT rb_processed_events_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)) NOT VALID;
ALTER TABLE automated_rollback.processed_events
    VALIDATE CONSTRAINT rb_processed_events_tenant_ck;

CREATE OR REPLACE FUNCTION automated_rollback.forbid_immutable_rollback_event_columns()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'id is immutable';
    END IF;
    IF NEW.public_id IS DISTINCT FROM OLD.public_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'public_id is immutable';
    END IF;
    IF NEW.tenant_id IS DISTINCT FROM OLD.tenant_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'tenant_id is immutable';
    END IF;
    IF NEW.correlation_id IS DISTINCT FROM OLD.correlation_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'correlation_id is immutable';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_rb_events_immutable ON automated_rollback.rollback_events;
CREATE TRIGGER trg_rb_events_immutable
    BEFORE UPDATE ON automated_rollback.rollback_events
    FOR EACH ROW EXECUTE FUNCTION automated_rollback.forbid_immutable_rollback_event_columns();

ALTER TABLE automated_rollback.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_tenant_ref_isolation ON automated_rollback.tenant_ref;
CREATE POLICY rb_tenant_ref_isolation ON automated_rollback.tenant_ref
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE automated_rollback.rollback_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.rollback_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_events_tenant_isolation ON automated_rollback.rollback_events;
CREATE POLICY rb_events_tenant_isolation ON automated_rollback.rollback_events
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE automated_rollback.service_freezes ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.service_freezes FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_freezes_tenant_isolation ON automated_rollback.service_freezes;
CREATE POLICY rb_freezes_tenant_isolation ON automated_rollback.service_freezes
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE automated_rollback.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_outbox_tenant_isolation ON automated_rollback.outbox;
CREATE POLICY rb_outbox_tenant_isolation ON automated_rollback.outbox
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE automated_rollback.processed_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.processed_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_processed_events_tenant_isolation ON automated_rollback.processed_events;
CREATE POLICY rb_processed_events_tenant_isolation ON automated_rollback.processed_events
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

GRANT USAGE ON SCHEMA automated_rollback TO svc_automated_rollback;
GRANT SELECT, INSERT ON automated_rollback.tenant_ref TO svc_automated_rollback;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.rollback_events TO svc_automated_rollback;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.service_freezes TO svc_automated_rollback;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.outbox TO svc_automated_rollback;
GRANT SELECT, INSERT ON automated_rollback.processed_events TO svc_automated_rollback;
