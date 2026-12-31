-- migration:      20261231170000
-- description:    create the integrations a tenant configures
-- author:         platform-core
-- date:           2026-12-31T17:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE OR REPLACE FUNCTION server_deployment.touch_versioned_row() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.version = OLD.version + 1;
    NEW.updated_at = now();
    RETURN NEW;
END
$$;

CREATE TABLE IF NOT EXISTS server_deployment.monitoring_integrations (
    tenant_id VARCHAR(128) NOT NULL,
    name VARCHAR(63) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    monitors VARCHAR(128) NOT NULL,
    spec JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT monitoring_integrations_pk PRIMARY KEY (tenant_id, name),
    CONSTRAINT monitoring_integrations_kind_ck CHECK (kind IN ('agent', 'collector')),
    CONSTRAINT monitoring_integrations_spec_ck CHECK (jsonb_typeof(spec) = 'object')
);
ALTER TABLE server_deployment.monitoring_integrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.monitoring_integrations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS monitoring_integrations_tenant_isolation ON server_deployment.monitoring_integrations;
CREATE POLICY monitoring_integrations_tenant_isolation ON server_deployment.monitoring_integrations
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.monitoring_integrations FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON server_deployment.monitoring_integrations TO svc_server_deployment;

DROP TRIGGER IF EXISTS monitoring_integrations_touch ON server_deployment.monitoring_integrations;
CREATE TRIGGER monitoring_integrations_touch BEFORE UPDATE ON server_deployment.monitoring_integrations
    FOR EACH ROW EXECUTE FUNCTION server_deployment.touch_versioned_row();
