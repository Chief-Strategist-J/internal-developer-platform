-- migration:      20261230120000
-- description:    server setup runs, web server choice, certificate and DNS state, image releases
-- author:         platform-core
-- date:           2026-12-30T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ADD COLUMN | TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.servers
    ADD COLUMN IF NOT EXISTS web_server VARCHAR(16) NOT NULL DEFAULT 'nginx',
    ADD COLUMN IF NOT EXISTS active_web_server VARCHAR(16) NOT NULL DEFAULT 'nginx';

ALTER TABLE server_deployment.apps
    ADD COLUMN IF NOT EXISTS cert_expires_at TIMESTAMPTZ NULL,
    ADD COLUMN IF NOT EXISTS cert_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dns_provider VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dns_zone VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dns_connection VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dns_type VARCHAR(8) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dns_value VARCHAR(255) NOT NULL DEFAULT '';

ALTER TABLE server_deployment.releases
    ADD COLUMN IF NOT EXISTS source VARCHAR(8) NOT NULL DEFAULT 'commit',
    ADD COLUMN IF NOT EXISTS run_id VARCHAR(64) NOT NULL DEFAULT '';

ALTER TABLE server_deployment.servers DROP CONSTRAINT IF EXISTS servers_web_server_ck;
ALTER TABLE server_deployment.servers ADD CONSTRAINT servers_web_server_ck CHECK (web_server IN ('nginx', 'apache', 'traefik')) NOT VALID;
ALTER TABLE server_deployment.servers VALIDATE CONSTRAINT servers_web_server_ck;

ALTER TABLE server_deployment.servers DROP CONSTRAINT IF EXISTS servers_active_web_server_ck;
ALTER TABLE server_deployment.servers ADD CONSTRAINT servers_active_web_server_ck CHECK (active_web_server IN ('nginx', 'apache', 'traefik')) NOT VALID;
ALTER TABLE server_deployment.servers VALIDATE CONSTRAINT servers_active_web_server_ck;

ALTER TABLE server_deployment.releases DROP CONSTRAINT IF EXISTS releases_source_ck;
ALTER TABLE server_deployment.releases ADD CONSTRAINT releases_source_ck CHECK (source IN ('commit', 'image')) NOT VALID;
ALTER TABLE server_deployment.releases VALIDATE CONSTRAINT releases_source_ck;

CREATE TABLE IF NOT EXISTS server_deployment.setup_runs (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    web_server VARCHAR(16) NOT NULL,
    status VARCHAR(16) NOT NULL,
    failure TEXT NOT NULL DEFAULT '',
    log TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ NULL,
    CONSTRAINT setup_runs_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT setup_runs_server_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT setup_runs_status_ck CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED'))
);
CREATE INDEX IF NOT EXISTS idx_setup_runs_server ON server_deployment.setup_runs (tenant_id, server_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX IF NOT EXISTS setup_runs_one_running_uq ON server_deployment.setup_runs (tenant_id, server_id) WHERE status = 'RUNNING';

ALTER TABLE server_deployment.setup_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.setup_runs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS setup_runs_tenant_isolation ON server_deployment.setup_runs;
CREATE POLICY setup_runs_tenant_isolation ON server_deployment.setup_runs
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.setup_runs FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON server_deployment.setup_runs TO svc_server_deployment;
