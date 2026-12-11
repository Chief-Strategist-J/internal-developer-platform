-- migration:      20261212110400
-- description:    create secrets_outbox transactional outbox with tenant and relay RLS, published_at-only update guard and published-only prune function
-- author:         platform-core
-- date:           2026-12-12T11:04:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | TRIGGER | FUNCTION | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.secrets_outbox (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(255) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    schema_version VARCHAR(32) NOT NULL,
    visibility VARCHAR(16) NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    published_at TIMESTAMPTZ,
    CONSTRAINT secrets_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT secrets_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT secrets_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT secrets_outbox_aggregate_type_ck CHECK (aggregate_type <> '' AND aggregate_type = btrim(aggregate_type)),
    CONSTRAINT secrets_outbox_aggregate_id_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT secrets_outbox_type_ck CHECK (event_type ~ '^secrets-management\.audit\.[a-z0-9_]+\.v[0-9]+$'),
    CONSTRAINT secrets_outbox_schema_version_ck CHECK (schema_version ~ '^v[0-9]+$'),
    CONSTRAINT secrets_outbox_visibility_ck CHECK (visibility IN ('internal', 'integration')),
    CONSTRAINT secrets_outbox_payload_ck CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT secrets_outbox_headers_ck CHECK (jsonb_typeof(headers) = 'object' AND headers->>'schema_version' = schema_version)
);

CREATE INDEX IF NOT EXISTS idx_secrets_outbox_unpublished
    ON secrets_management.secrets_outbox (occurred_at, id)
    WHERE published_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_secrets_outbox_published
    ON secrets_management.secrets_outbox (published_at)
    WHERE published_at IS NOT NULL;

ALTER TABLE secrets_management.secrets_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.secrets_outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS secrets_outbox_tenant_select ON secrets_management.secrets_outbox;
CREATE POLICY secrets_outbox_tenant_select ON secrets_management.secrets_outbox
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secrets_outbox_tenant_insert ON secrets_management.secrets_outbox;
CREATE POLICY secrets_outbox_tenant_insert ON secrets_management.secrets_outbox
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secrets_outbox_relay_select ON secrets_management.secrets_outbox;
CREATE POLICY secrets_outbox_relay_select ON secrets_management.secrets_outbox
    FOR SELECT TO svc_secrets_management_relay
    USING (true);

DROP POLICY IF EXISTS secrets_outbox_relay_update ON secrets_management.secrets_outbox;
CREATE POLICY secrets_outbox_relay_update ON secrets_management.secrets_outbox
    FOR UPDATE TO svc_secrets_management_relay
    USING (published_at IS NULL)
    WITH CHECK (published_at IS NOT NULL);

DROP POLICY IF EXISTS secrets_outbox_prune ON secrets_management.secrets_outbox;
CREATE POLICY secrets_outbox_prune ON secrets_management.secrets_outbox
    FOR DELETE
    USING (published_at IS NOT NULL);

CREATE OR REPLACE FUNCTION secrets_management.secrets_outbox_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.published_at IS NOT NULL
       OR NEW.published_at IS NULL
       OR (to_jsonb(NEW) - 'published_at') IS DISTINCT FROM (to_jsonb(OLD) - 'published_at') THEN
        RAISE EXCEPTION 'secrets_management: secrets_outbox allows only a one-time published_at update'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS secrets_outbox_guard_update ON secrets_management.secrets_outbox;
CREATE TRIGGER secrets_outbox_guard_update
    BEFORE UPDATE ON secrets_management.secrets_outbox
    FOR EACH ROW EXECUTE FUNCTION secrets_management.secrets_outbox_guard_update();

CREATE OR REPLACE FUNCTION secrets_management.secrets_outbox_guard_delete()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.published_at IS NULL
       OR current_user::text IS DISTINCT FROM (SELECT relowner::regrole::text FROM pg_class WHERE oid = TG_RELID) THEN
        RAISE EXCEPTION 'secrets_management: secrets_outbox allows DELETE only of published rows through secrets_outbox_prune'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN OLD;
END
$fn$;

DROP TRIGGER IF EXISTS secrets_outbox_no_delete ON secrets_management.secrets_outbox;
CREATE TRIGGER secrets_outbox_no_delete
    BEFORE DELETE ON secrets_management.secrets_outbox
    FOR EACH ROW EXECUTE FUNCTION secrets_management.secrets_outbox_guard_delete();

DROP TRIGGER IF EXISTS secrets_outbox_no_truncate ON secrets_management.secrets_outbox;
CREATE TRIGGER secrets_outbox_no_truncate
    BEFORE TRUNCATE ON secrets_management.secrets_outbox
    FOR EACH STATEMENT EXECUTE FUNCTION secrets_management.reject_mutation();

CREATE OR REPLACE FUNCTION secrets_management.secrets_outbox_prune(retention INTERVAL)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
    removed BIGINT;
BEGIN
    IF retention IS NULL OR retention <= INTERVAL '0' THEN
        RAISE EXCEPTION 'secrets_management: secrets_outbox_prune requires a positive retention'
            USING ERRCODE = '22023';
    END IF;
    DELETE FROM secrets_management.secrets_outbox
    WHERE published_at IS NOT NULL AND published_at < NOW() - retention;
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END
$fn$;

REVOKE ALL ON FUNCTION secrets_management.secrets_outbox_prune(INTERVAL) FROM PUBLIC;
REVOKE ALL ON secrets_management.secrets_outbox FROM PUBLIC;

GRANT EXECUTE ON FUNCTION secrets_management.secrets_outbox_prune(INTERVAL) TO svc_secrets_management_relay;
GRANT SELECT, INSERT ON secrets_management.secrets_outbox TO svc_secrets_management;
GRANT SELECT ON secrets_management.secrets_outbox TO svc_secrets_management_relay;
GRANT UPDATE (published_at) ON secrets_management.secrets_outbox TO svc_secrets_management_relay;
