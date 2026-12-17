-- migration:      20261217100000
-- description:    create self_service_provisioning.gcp_connections per-tenant GCP access holding a secrets-management reference only
-- author:         platform-core
-- date:           2026-12-17T10:00:00Z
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

CREATE TABLE IF NOT EXISTS self_service_provisioning.gcp_connections (
    tenant_id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    api_base_url VARCHAR(512) NOT NULL,
    credential_ref VARCHAR(256) NOT NULL,
    poll_interval_seconds INTEGER NOT NULL,
    operation_timeout_seconds INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT gcp_connections_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT gcp_connections_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT gcp_connections_project_ck CHECK (project_id <> '' AND project_id = btrim(project_id)),
    CONSTRAINT gcp_connections_url_ck CHECK (api_base_url ~ '^https?://' AND api_base_url = btrim(api_base_url)),
    CONSTRAINT gcp_connections_timing_ck CHECK (poll_interval_seconds > 0 AND operation_timeout_seconds > 0),
    CONSTRAINT gcp_connections_credential_ref_ck CHECK (credential_ref <> '' AND credential_ref = btrim(credential_ref))
);

ALTER TABLE self_service_provisioning.gcp_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE self_service_provisioning.gcp_connections FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS gcp_connections_tenant_isolation ON self_service_provisioning.gcp_connections;
CREATE POLICY gcp_connections_tenant_isolation ON self_service_provisioning.gcp_connections
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON self_service_provisioning.gcp_connections FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON self_service_provisioning.gcp_connections TO svc_self_service_provisioning;
