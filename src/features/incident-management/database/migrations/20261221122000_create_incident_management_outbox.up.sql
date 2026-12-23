SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS incident_management.outbox (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(64) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    schema_version VARCHAR(32) NOT NULL DEFAULT 'v1',
    payload_json JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ NULL,
    CONSTRAINT incident_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT incident_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT incident_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT incident_outbox_agg_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT incident_outbox_evt_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT incident_outbox_payload_ck CHECK (jsonb_typeof(payload_json) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_incident_outbox_unpub
    ON incident_management.outbox (occurred_at)
    WHERE published_at IS NULL;

CREATE OR REPLACE FUNCTION incident_management.outbox_guard_immutable()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'incident_management.outbox is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'incident_management.outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on incident_management.outbox';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_incident_outbox_immutable ON incident_management.outbox;
CREATE TRIGGER trg_incident_outbox_immutable
    BEFORE UPDATE OR DELETE ON incident_management.outbox
    FOR EACH ROW EXECUTE FUNCTION incident_management.outbox_guard_immutable();

ALTER TABLE incident_management.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS incident_outbox_tenant_isolation ON incident_management.outbox;
CREATE POLICY incident_outbox_tenant_isolation ON incident_management.outbox
    USING (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
        OR pg_has_role(current_user, 'svc_incident_management_worker', 'MEMBER')
    )
    WITH CHECK (
        tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
        OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
    );

REVOKE ALL ON incident_management.outbox FROM PUBLIC;
GRANT SELECT, INSERT ON incident_management.outbox TO svc_incident_management;
GRANT SELECT ON incident_management.outbox TO svc_incident_management_worker, svc_platform_worker;
GRANT UPDATE (published_at) ON incident_management.outbox TO svc_incident_management_worker, svc_platform_worker;
