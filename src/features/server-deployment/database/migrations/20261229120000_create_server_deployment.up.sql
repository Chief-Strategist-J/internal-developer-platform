-- migration:      20261229120000
-- description:    create server_deployment servers, apps, releases and outbox with FORCE row level security
-- author:         platform-core
-- date:           2026-12-29T12:00:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.servers (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    name VARCHAR(63) NOT NULL,
    host VARCHAR(253) NOT NULL,
    port INTEGER NOT NULL,
    username VARCHAR(32) NOT NULL,
    host_key TEXT NOT NULL,
    fingerprint VARCHAR(128) NOT NULL,
    trusted BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT servers_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT servers_name_uq UNIQUE (tenant_id, name),
    CONSTRAINT servers_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT servers_port_ck CHECK (port BETWEEN 1 AND 65535)
);

CREATE TABLE IF NOT EXISTS server_deployment.apps (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    name VARCHAR(63) NOT NULL,
    repository_id VARCHAR(128) NOT NULL,
    dockerfile VARCHAR(255) NOT NULL,
    container_port INTEGER NOT NULL,
    hostname VARCHAR(253) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT apps_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT apps_server_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id),
    CONSTRAINT apps_name_uq UNIQUE (tenant_id, server_id, name),
    CONSTRAINT apps_hostname_uq UNIQUE (tenant_id, server_id, hostname),
    CONSTRAINT apps_port_ck CHECK (container_port BETWEEN 1 AND 65535)
);

CREATE TABLE IF NOT EXISTS server_deployment.releases (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    app_id VARCHAR(64) NOT NULL,
    commit_sha CHAR(40) NOT NULL,
    image VARCHAR(255) NOT NULL,
    reuse_image BOOLEAN NOT NULL DEFAULT false,
    host_port INTEGER NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL,
    failure TEXT NOT NULL DEFAULT '',
    log TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ NULL,
    CONSTRAINT releases_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT releases_app_fk FOREIGN KEY (tenant_id, app_id) REFERENCES server_deployment.apps (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT releases_status_ck CHECK (status IN ('DEPLOYING', 'LIVE', 'FAILED', 'SUPERSEDED'))
);
CREATE INDEX IF NOT EXISTS idx_releases_app ON server_deployment.releases (tenant_id, app_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX IF NOT EXISTS releases_one_deploying_uq ON server_deployment.releases (tenant_id, app_id) WHERE status = 'DEPLOYING';
CREATE UNIQUE INDEX IF NOT EXISTS releases_one_live_uq ON server_deployment.releases (tenant_id, app_id) WHERE status = 'LIVE';

CREATE TABLE IF NOT EXISTS server_deployment.outbox_events (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    aggregate_type VARCHAR(64) NOT NULL,
    aggregate_id VARCHAR(64) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    payload_json JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT outbox_events_pkey PRIMARY KEY (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS idx_outbox_events_unpublished ON server_deployment.outbox_events (attempts, occurred_at, id) WHERE published_at IS NULL;

ALTER TABLE server_deployment.servers ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.servers FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS servers_tenant_isolation ON server_deployment.servers;
CREATE POLICY servers_tenant_isolation ON server_deployment.servers
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.servers FROM PUBLIC;

ALTER TABLE server_deployment.apps ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.apps FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS apps_tenant_isolation ON server_deployment.apps;
CREATE POLICY apps_tenant_isolation ON server_deployment.apps
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.apps FROM PUBLIC;

ALTER TABLE server_deployment.releases ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.releases FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS releases_tenant_isolation ON server_deployment.releases;
CREATE POLICY releases_tenant_isolation ON server_deployment.releases
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.releases FROM PUBLIC;

ALTER TABLE server_deployment.outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.outbox_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS outbox_events_tenant_isolation ON server_deployment.outbox_events;
CREATE POLICY outbox_events_tenant_isolation ON server_deployment.outbox_events
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.outbox_events FROM PUBLIC;

GRANT SELECT, INSERT, UPDATE, DELETE ON server_deployment.servers, server_deployment.apps, server_deployment.releases TO svc_server_deployment;
GRANT SELECT, INSERT ON server_deployment.outbox_events TO svc_server_deployment;
GRANT UPDATE (published_at, attempts) ON server_deployment.outbox_events TO svc_server_deployment;
SELECT idp_shared.apply_outbox_relay_policy('server_deployment.outbox_events', 'cdc_server_deployment');
