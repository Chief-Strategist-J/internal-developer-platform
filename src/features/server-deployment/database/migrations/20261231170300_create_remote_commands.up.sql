-- migration:      20261231170300
-- description:    create the append only history of monitoring commands
-- author:         platform-core
-- date:           2026-12-31T17:03:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.remote_commands (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    plan_id VARCHAR(64) NOT NULL,
    target VARCHAR(63) NOT NULL,
    actor_id VARCHAR(128) NOT NULL,
    command TEXT NOT NULL,
    succeeded BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT remote_commands_pk PRIMARY KEY (tenant_id, id)
);
ALTER TABLE server_deployment.remote_commands ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.remote_commands FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS remote_commands_tenant_isolation ON server_deployment.remote_commands;
CREATE POLICY remote_commands_tenant_isolation ON server_deployment.remote_commands
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.remote_commands FROM PUBLIC;
GRANT SELECT, INSERT ON server_deployment.remote_commands TO svc_server_deployment;
CREATE INDEX IF NOT EXISTS idx_remote_commands_page ON server_deployment.remote_commands (tenant_id, created_at DESC, id DESC);
