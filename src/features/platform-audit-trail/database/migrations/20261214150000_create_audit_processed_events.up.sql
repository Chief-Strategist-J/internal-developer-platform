-- migration:      20261214150000
-- description:    create processed_events inbox (H-53, D-04) with RLS and a retention prune function
-- author:         platform-core
-- date:           2026-12-14T15:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | FUNCTION | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS platform_audit_trail.processed_events (
    tenant_id VARCHAR(128) NOT NULL,
    event_id VARCHAR(255) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT audit_processed_events_pk PRIMARY KEY (tenant_id, event_id),
    CONSTRAINT audit_processed_events_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT audit_processed_events_id_ck CHECK (event_id <> ''),
    CONSTRAINT audit_processed_events_type_ck CHECK (event_type <> '')
);

CREATE INDEX IF NOT EXISTS idx_audit_processed_events_at
    ON platform_audit_trail.processed_events (processed_at);

ALTER TABLE platform_audit_trail.processed_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_trail.processed_events FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS audit_processed_events_tenant_select ON platform_audit_trail.processed_events;
CREATE POLICY audit_processed_events_tenant_select ON platform_audit_trail.processed_events
    FOR SELECT TO svc_platform_audit_trail
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_processed_events_tenant_insert ON platform_audit_trail.processed_events;
CREATE POLICY audit_processed_events_tenant_insert ON platform_audit_trail.processed_events
    FOR INSERT TO svc_platform_audit_trail
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_processed_events_prune ON platform_audit_trail.processed_events;
CREATE POLICY audit_processed_events_prune ON platform_audit_trail.processed_events
    FOR DELETE
    USING (true);

CREATE OR REPLACE FUNCTION platform_audit_trail.processed_events_prune(retention INTERVAL)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
DECLARE
    removed BIGINT;
BEGIN
    IF retention IS NULL OR retention <= INTERVAL '0' THEN
        RAISE EXCEPTION 'platform_audit_trail: processed_events_prune requires a positive retention'
            USING ERRCODE = '22023';
    END IF;
    DELETE FROM platform_audit_trail.processed_events
    WHERE processed_at < NOW() - retention;
    GET DIAGNOSTICS removed = ROW_COUNT;
    RETURN removed;
END
$fn$;

REVOKE ALL ON FUNCTION platform_audit_trail.processed_events_prune(INTERVAL) FROM PUBLIC;
REVOKE ALL ON platform_audit_trail.processed_events FROM PUBLIC;

GRANT EXECUTE ON FUNCTION platform_audit_trail.processed_events_prune(INTERVAL) TO svc_platform_audit_trail_relay;
GRANT SELECT, INSERT ON platform_audit_trail.processed_events TO svc_platform_audit_trail;
