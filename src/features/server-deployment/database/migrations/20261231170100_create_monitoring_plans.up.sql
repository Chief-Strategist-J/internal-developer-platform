-- migration:      20261231170100
-- description:    create versioned monitoring plans
-- author:         platform-core
-- date:           2026-12-31T17:01:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.monitoring_plans (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    discovery_id VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL,
    items JSONB NOT NULL,
    warnings JSONB NOT NULL,
    failure TEXT NOT NULL DEFAULT '',
    approved_by VARCHAR(128) NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT monitoring_plans_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT monitoring_plans_server_id_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT monitoring_plans_status_ck CHECK (status IN ('DRAFT', 'APPROVED', 'REJECTED', 'EXECUTING', 'EXECUTED', 'FAILED', 'ROLLING_BACK', 'ROLLED_BACK'))
);
ALTER TABLE server_deployment.monitoring_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.monitoring_plans FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS monitoring_plans_tenant_isolation ON server_deployment.monitoring_plans;
CREATE POLICY monitoring_plans_tenant_isolation ON server_deployment.monitoring_plans
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.monitoring_plans FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON server_deployment.monitoring_plans TO svc_server_deployment;

DROP TRIGGER IF EXISTS monitoring_plans_touch ON server_deployment.monitoring_plans;
CREATE TRIGGER monitoring_plans_touch BEFORE UPDATE ON server_deployment.monitoring_plans
    FOR EACH ROW EXECUTE FUNCTION server_deployment.touch_versioned_row();
CREATE INDEX IF NOT EXISTS idx_monitoring_plans_page ON server_deployment.monitoring_plans (tenant_id, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_monitoring_plans_server ON server_deployment.monitoring_plans (tenant_id, server_id);
CREATE UNIQUE INDEX IF NOT EXISTS monitoring_plans_one_running_uk ON server_deployment.monitoring_plans (tenant_id, server_id) WHERE status IN ('EXECUTING', 'ROLLING_BACK');
