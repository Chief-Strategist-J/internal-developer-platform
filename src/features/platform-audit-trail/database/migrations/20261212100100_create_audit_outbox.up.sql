-- migration:      20261212100100
-- description:    create audit_outbox transactional outbox with RLS and relay-only RLS, published_at-only update guard and published-only prune function
-- author:         platform-core
-- date:           2026-12-12T10:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | TRIGGER | FUNCTION | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS platform_audit_trail.audit_outbox (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(255) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    schema_version VARCHAR(32) NOT NULL,
    tier SMALLINT NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    occurred_at_ns BIGINT NOT NULL,
    published_at TIMESTAMPTZ,
    relay_attempts INT NOT NULL DEFAULT 0,
    CONSTRAINT audit_outbox_relay_attempts_ck CHECK (relay_attempts >= 0),
    CONSTRAINT audit_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT audit_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT audit_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT audit_outbox_aggregate_type_ck CHECK (aggregate_type <> '' AND aggregate_type = btrim(aggregate_type)),
    CONSTRAINT audit_outbox_aggregate_id_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT audit_outbox_type_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT audit_outbox_schema_version_ck CHECK (schema_version ~ '^v[0-9]+$'),
    CONSTRAINT audit_outbox_tier_ck CHECK (tier IN (0, 1)),
    CONSTRAINT audit_outbox_payload_ck CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT audit_outbox_headers_ck CHECK (jsonb_typeof(headers) = 'object' AND headers->>'schema_version' = schema_version)
);

CREATE INDEX IF NOT EXISTS idx_audit_outbox_unpublished
    ON platform_audit_trail.audit_outbox (relay_attempts, occurred_at, id)
    WHERE published_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_audit_outbox_published
    ON platform_audit_trail.audit_outbox (published_at)
    WHERE published_at IS NOT NULL;

ALTER TABLE platform_audit_trail.audit_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_trail.audit_outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS audit_outbox_tenant_isolation ON platform_audit_trail.audit_outbox;
DROP POLICY IF EXISTS audit_outbox_tenant_select ON platform_audit_trail.audit_outbox;
CREATE POLICY audit_outbox_tenant_select ON platform_audit_trail.audit_outbox
    FOR SELECT TO svc_platform_audit_trail
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_outbox_tenant_insert ON platform_audit_trail.audit_outbox;
CREATE POLICY audit_outbox_tenant_insert ON platform_audit_trail.audit_outbox
    FOR INSERT TO svc_platform_audit_trail
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_outbox_relay_select ON platform_audit_trail.audit_outbox;
CREATE POLICY audit_outbox_relay_select ON platform_audit_trail.audit_outbox
    FOR SELECT TO svc_platform_audit_trail_relay
    USING (true);

DROP POLICY IF EXISTS audit_outbox_relay_update ON platform_audit_trail.audit_outbox;
CREATE POLICY audit_outbox_relay_update ON platform_audit_trail.audit_outbox
    FOR UPDATE TO svc_platform_audit_trail_relay
    USING (published_at IS NULL)
    WITH CHECK (true);

DROP POLICY IF EXISTS audit_outbox_prune ON platform_audit_trail.audit_outbox;
CREATE POLICY audit_outbox_prune ON platform_audit_trail.audit_outbox
    FOR DELETE
    USING (published_at IS NOT NULL);

CREATE OR REPLACE FUNCTION platform_audit_trail.audit_outbox_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.published_at IS NOT NULL
       OR (to_jsonb(NEW) - 'published_at' - 'relay_attempts') IS DISTINCT FROM (to_jsonb(OLD) - 'published_at' - 'relay_attempts')
       OR NOT ((NEW.published_at IS NOT NULL AND NEW.relay_attempts = OLD.relay_attempts)
            OR (NEW.published_at IS NULL AND NEW.relay_attempts = OLD.relay_attempts + 1)) THEN
        RAISE EXCEPTION 'platform_audit_trail: audit_outbox allows only a one-time published_at update or a relay_attempts increment'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS audit_outbox_guard_update ON platform_audit_trail.audit_outbox;
CREATE TRIGGER audit_outbox_guard_update
    BEFORE UPDATE ON platform_audit_trail.audit_outbox
    FOR EACH ROW EXECUTE FUNCTION platform_audit_trail.audit_outbox_guard_update();

CREATE OR REPLACE FUNCTION platform_audit_trail.audit_outbox_guard_delete()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.published_at IS NULL
       OR current_user::text IS DISTINCT FROM (SELECT relowner::regrole::text FROM pg_class WHERE oid = TG_RELID) THEN
        RAISE EXCEPTION 'platform_audit_trail: audit_outbox allows DELETE only of published rows through audit_outbox_prune'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN OLD;
END
$fn$;

DROP TRIGGER IF EXISTS audit_outbox_no_delete ON platform_audit_trail.audit_outbox;
CREATE TRIGGER audit_outbox_no_delete
    BEFORE DELETE ON platform_audit_trail.audit_outbox
    FOR EACH ROW EXECUTE FUNCTION platform_audit_trail.audit_outbox_guard_delete();

DROP TRIGGER IF EXISTS audit_outbox_no_truncate ON platform_audit_trail.audit_outbox;
CREATE TRIGGER audit_outbox_no_truncate
    BEFORE TRUNCATE ON platform_audit_trail.audit_outbox
    FOR EACH STATEMENT EXECUTE FUNCTION platform_audit_trail.audit_reject_mutation();

CREATE OR REPLACE FUNCTION platform_audit_trail.audit_outbox_prune(retention INTERVAL)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
    removed BIGINT;
BEGIN
    IF retention IS NULL OR retention <= INTERVAL '0' THEN
        RAISE EXCEPTION 'platform_audit_trail: audit_outbox_prune requires a positive retention'
            USING ERRCODE = '22023';
    END IF;
    DELETE FROM platform_audit_trail.audit_outbox
    WHERE published_at IS NOT NULL AND published_at < NOW() - retention;
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END
$fn$;

REVOKE ALL ON FUNCTION platform_audit_trail.audit_outbox_prune(INTERVAL) FROM PUBLIC;
REVOKE ALL ON platform_audit_trail.audit_outbox FROM PUBLIC;

GRANT EXECUTE ON FUNCTION platform_audit_trail.audit_outbox_prune(INTERVAL) TO svc_platform_audit_trail_relay;
GRANT SELECT, INSERT ON platform_audit_trail.audit_outbox TO svc_platform_audit_trail;
GRANT SELECT ON platform_audit_trail.audit_outbox TO svc_platform_audit_trail_relay;
GRANT UPDATE (published_at, relay_attempts) ON platform_audit_trail.audit_outbox TO svc_platform_audit_trail_relay;
