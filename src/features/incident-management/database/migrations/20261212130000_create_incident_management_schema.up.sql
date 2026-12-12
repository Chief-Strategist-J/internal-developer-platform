-- migration:      20261212130000
-- description:    create incident_management schema, roles, webhook inbox, incidents and append-only timeline with RLS
-- author:         platform-core
-- date:           2026-12-12T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for new tables only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | ROLE | TABLE | INDEX | RLS | TRIGGER | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE SCHEMA IF NOT EXISTS incident_management;
REVOKE ALL ON SCHEMA incident_management FROM PUBLIC;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_incident_management') THEN
        CREATE ROLE svc_incident_management NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_incident_management_worker') THEN
        CREATE ROLE svc_incident_management_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT svc_incident_management, svc_incident_management_worker TO idp_app;
    END IF;
END $$;

GRANT USAGE ON SCHEMA incident_management TO svc_incident_management, svc_incident_management_worker;

CREATE TABLE IF NOT EXISTS incident_management.webhook_inbox (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    body BYTEA NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    processed_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT webhook_inbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT webhook_inbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT webhook_inbox_attempts_ck CHECK (attempts >= 0)
);

CREATE INDEX IF NOT EXISTS idx_webhook_inbox_pending
    ON incident_management.webhook_inbox (received_at)
    WHERE processed_at IS NULL;

CREATE TABLE IF NOT EXISTS incident_management.incidents (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    fingerprint VARCHAR(64) NOT NULL,
    service TEXT NOT NULL,
    cluster TEXT NOT NULL,
    environment TEXT NOT NULL,
    title TEXT NOT NULL,
    severity VARCHAR(8) NOT NULL,
    state VARCHAR(16) NOT NULL,
    tier INTEGER NOT NULL,
    attempts INTEGER NOT NULL,
    version INTEGER NOT NULL,
    next_escalation_at TIMESTAMPTZ,
    opened_at TIMESTAMPTZ NOT NULL,
    last_alert_at TIMESTAMPTZ NOT NULL,
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by TEXT NOT NULL DEFAULT '',
    resolved_at TIMESTAMPTZ,
    resolved_by TEXT NOT NULL DEFAULT '',
    postmortem_review_due_at TIMESTAMPTZ,
    postmortem_actions_due_at TIMESTAMPTZ,
    CONSTRAINT incidents_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT incidents_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT incidents_severity_ck CHECK (severity IN ('sev1', 'sev2', 'sev3', 'sev4')),
    CONSTRAINT incidents_state_ck CHECK (state IN ('declared', 'on_call_paged', 'acknowledged', 'resolved')),
    CONSTRAINT incidents_counters_ck CHECK (tier >= 0 AND attempts >= 0 AND version >= 1),
    CONSTRAINT incidents_resolved_ck CHECK ((state = 'resolved') = (resolved_at IS NOT NULL)),
    CONSTRAINT incidents_postmortem_ck CHECK (
        state <> 'resolved' OR severity NOT IN ('sev1', 'sev2')
        OR (postmortem_review_due_at IS NOT NULL AND postmortem_actions_due_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS idx_incidents_open_fingerprint
    ON incident_management.incidents (tenant_id, fingerprint, opened_at DESC)
    WHERE state <> 'resolved';

CREATE INDEX IF NOT EXISTS idx_incidents_due
    ON incident_management.incidents (next_escalation_at)
    WHERE next_escalation_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS incident_management.incident_timeline (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    incident_id VARCHAR(128) NOT NULL,
    kind VARCHAR(32) NOT NULL,
    alert_key VARCHAR(64) NOT NULL,
    detail JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT incident_timeline_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT incident_timeline_incident_fk FOREIGN KEY (tenant_id, incident_id)
        REFERENCES incident_management.incidents (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT incident_timeline_detail_ck CHECK (jsonb_typeof(detail) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_incident_timeline_incident
    ON incident_management.incident_timeline (tenant_id, incident_id, alert_key);

CREATE OR REPLACE FUNCTION incident_management.incidents_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.state = 'resolved' OR (OLD.state = 'acknowledged' AND NEW.state NOT IN ('acknowledged', 'resolved'))
       OR NEW.fingerprint <> OLD.fingerprint OR NEW.tenant_id <> OLD.tenant_id THEN
        RAISE EXCEPTION 'incident_management: incident update is rejected' USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS incidents_guard_update ON incident_management.incidents;
CREATE TRIGGER incidents_guard_update
    BEFORE UPDATE ON incident_management.incidents
    FOR EACH ROW EXECUTE FUNCTION incident_management.incidents_guard_update();

ALTER TABLE incident_management.webhook_inbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.webhook_inbox FORCE ROW LEVEL SECURITY;
ALTER TABLE incident_management.incidents ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.incidents FORCE ROW LEVEL SECURITY;
ALTER TABLE incident_management.incident_timeline ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.incident_timeline FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS webhook_inbox_tenant ON incident_management.webhook_inbox;
CREATE POLICY webhook_inbox_tenant ON incident_management.webhook_inbox
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS webhook_inbox_worker ON incident_management.webhook_inbox;
CREATE POLICY webhook_inbox_worker ON incident_management.webhook_inbox
    FOR SELECT TO svc_incident_management_worker USING (true);

DROP POLICY IF EXISTS incidents_tenant ON incident_management.incidents;
CREATE POLICY incidents_tenant ON incident_management.incidents
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS incidents_worker_select ON incident_management.incidents;
CREATE POLICY incidents_worker_select ON incident_management.incidents
    FOR SELECT TO svc_incident_management_worker USING (true);

DROP POLICY IF EXISTS incidents_worker_claim ON incident_management.incidents;
CREATE POLICY incidents_worker_claim ON incident_management.incidents
    FOR UPDATE TO svc_incident_management_worker USING (true) WITH CHECK (true);

DROP POLICY IF EXISTS incident_timeline_tenant ON incident_management.incident_timeline;
CREATE POLICY incident_timeline_tenant ON incident_management.incident_timeline
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON ALL TABLES IN SCHEMA incident_management FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON incident_management.webhook_inbox, incident_management.incidents TO svc_incident_management;
GRANT SELECT, INSERT ON incident_management.incident_timeline TO svc_incident_management;
GRANT SELECT ON incident_management.webhook_inbox, incident_management.incidents TO svc_incident_management_worker;
GRANT UPDATE (next_escalation_at) ON incident_management.incidents TO svc_incident_management_worker;
