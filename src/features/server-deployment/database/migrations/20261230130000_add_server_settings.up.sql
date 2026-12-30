-- migration:      20261230130000
-- description:    tenant overrides of server deployment settings
-- author:         platform-core
-- date:           2026-12-30T13:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS server_deployment.settings (
    tenant_id VARCHAR(128) NOT NULL,
    overrides JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT settings_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT settings_overrides_ck CHECK (jsonb_typeof(overrides) = 'object')
);
ALTER TABLE server_deployment.settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE server_deployment.settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS settings_tenant_isolation ON server_deployment.settings;
CREATE POLICY settings_tenant_isolation ON server_deployment.settings
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
REVOKE ALL ON server_deployment.settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON server_deployment.settings TO svc_server_deployment;
