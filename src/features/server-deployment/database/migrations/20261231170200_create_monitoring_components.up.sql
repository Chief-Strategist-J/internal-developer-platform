-- migration:      20261231170200
-- description:    create the components installed or adopted on a server
-- author:         platform-core
-- date:           2026-12-31T17:02:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.monitoring_components (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(64) NOT NULL,
    server_id VARCHAR(64) NOT NULL,
    plan_id VARCHAR(64) NOT NULL,
    name VARCHAR(63) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    spec JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT monitoring_components_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT monitoring_components_server_id_name_uk UNIQUE (tenant_id, server_id, name),
    CONSTRAINT monitoring_components_server_id_fk FOREIGN KEY (tenant_id, server_id) REFERENCES server_deployment.servers (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT monitoring_components_kind_ck CHECK (kind IN ('agent', 'collector'))
);
ALTER TABLE server_deployment.monitoring_components ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.monitoring_components FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS monitoring_components_tenant_isolation ON server_deployment.monitoring_components;
CREATE POLICY monitoring_components_tenant_isolation ON server_deployment.monitoring_components
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.monitoring_components FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON server_deployment.monitoring_components TO svc_server_deployment;
