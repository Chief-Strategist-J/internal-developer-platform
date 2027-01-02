-- migration:      20270101120000
-- description:    let a server opt in to a temporary copy of its logs and store that copy
-- author:         platform-core
-- date:           2027-01-01T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE server_deployment.servers ADD COLUMN IF NOT EXISTS collect_logs BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS server_deployment.server_logs (
    tenant_id VARCHAR(128) NOT NULL,
    id BIGINT GENERATED ALWAYS AS IDENTITY,
    server_id VARCHAR(64) NOT NULL,
    source VARCHAR(255) NOT NULL,
    logged_at TIMESTAMPTZ NOT NULL,
    line TEXT NOT NULL,
    CONSTRAINT server_logs_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT server_logs_server_id_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS server_logs_time_idx ON server_deployment.server_logs (tenant_id, server_id, logged_at DESC, id DESC);
ALTER TABLE server_deployment.server_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.server_logs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS server_logs_tenant_isolation ON server_deployment.server_logs;
CREATE POLICY server_logs_tenant_isolation ON server_deployment.server_logs
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.server_logs FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON server_deployment.server_logs TO svc_server_deployment;

DROP POLICY IF EXISTS servers_platform_read ON server_deployment.servers;
CREATE POLICY servers_platform_read ON server_deployment.servers
    FOR SELECT TO svc_platform_worker USING (current_setting('app.statement_scope', true) = 'platform');
GRANT SELECT (tenant_id, id) ON server_deployment.servers TO svc_platform_worker;
