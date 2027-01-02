-- migration:      20261231150000
-- description:    create server_deployment discovery_jobs with FORCE row level security
-- author:         platform-core
-- date:           2026-12-31T15:00:00Z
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

CREATE TABLE IF NOT EXISTS server_deployment.discovery_jobs (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL,
    failure TEXT NOT NULL DEFAULT '',
    sections JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ NULL,
    CONSTRAINT discovery_jobs_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT discovery_jobs_server_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT discovery_jobs_status_ck CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED'))
);
CREATE INDEX IF NOT EXISTS idx_discovery_jobs_server ON server_deployment.discovery_jobs (tenant_id, server_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX IF NOT EXISTS discovery_jobs_one_running_uq ON server_deployment.discovery_jobs (tenant_id, server_id) WHERE status = 'RUNNING';

ALTER TABLE server_deployment.discovery_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.discovery_jobs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS discovery_jobs_tenant_isolation ON server_deployment.discovery_jobs;
CREATE POLICY discovery_jobs_tenant_isolation ON server_deployment.discovery_jobs
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.discovery_jobs FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON server_deployment.discovery_jobs TO svc_server_deployment;
