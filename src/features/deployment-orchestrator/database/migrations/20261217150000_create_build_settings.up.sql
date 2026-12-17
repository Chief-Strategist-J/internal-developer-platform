-- migration:      20261217150000
-- description:    create deployment_orchestrator.build_settings per-tenant build setting overrides with optimistic version and FORCE row level security
-- author:         platform-core
-- date:           2026-12-17T15:00:00Z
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

CREATE TABLE IF NOT EXISTS deployment_orchestrator.build_settings (
    tenant_id VARCHAR(128) NOT NULL,
    image_repository_prefix VARCHAR(255) NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT build_settings_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT build_settings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT build_settings_prefix_ck CHECK (image_repository_prefix IS NULL OR (image_repository_prefix = btrim(image_repository_prefix) AND image_repository_prefix <> '')),
    CONSTRAINT build_settings_version_ck CHECK (version >= 1)
);

ALTER TABLE deployment_orchestrator.build_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.build_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS build_settings_tenant_isolation ON deployment_orchestrator.build_settings;
CREATE POLICY build_settings_tenant_isolation ON deployment_orchestrator.build_settings
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));

REVOKE ALL ON deployment_orchestrator.build_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON deployment_orchestrator.build_settings TO svc_deployment_orchestrator;
