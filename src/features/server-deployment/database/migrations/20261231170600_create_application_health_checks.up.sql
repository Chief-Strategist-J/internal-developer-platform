-- migration:      20261231170600
-- description:    create application health checks
-- author:         platform-core
-- date:           2026-12-31T17:06:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.application_health_checks (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    application_id VARCHAR(255) NOT NULL,
    type VARCHAR(8) NOT NULL,
    target TEXT NOT NULL,
    period_seconds INTEGER NOT NULL,
    timeout_seconds INTEGER NOT NULL,
    failure_threshold INTEGER NOT NULL,
    success_threshold INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT application_health_checks_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT application_health_checks_natural_uk UNIQUE (tenant_id, server_id, application_id, type, target),
    CONSTRAINT application_health_checks_server_id_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT application_health_checks_type_ck CHECK (type IN ('http', 'tcp')),
    CONSTRAINT application_health_checks_timing_ck CHECK (period_seconds > 0 AND timeout_seconds > 0 AND timeout_seconds <= period_seconds AND failure_threshold > 0 AND success_threshold > 0)
);
ALTER TABLE server_deployment.application_health_checks ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.application_health_checks FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS application_health_checks_tenant_isolation ON server_deployment.application_health_checks;
CREATE POLICY application_health_checks_tenant_isolation ON server_deployment.application_health_checks
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.application_health_checks FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON server_deployment.application_health_checks TO svc_server_deployment;
