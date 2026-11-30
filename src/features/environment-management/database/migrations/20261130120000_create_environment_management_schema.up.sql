-- migration:      20261130120000
-- description:    create environment_management schema, tenant_projects, and transitions per Data Contract v1.2
-- author:         platform-core
-- date:           2026-11-30T12:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         API-driven project onboarding (CREATE_NEW and ATTACH_EXISTING) without manual per-project config
-- entity:         environment_management
-- contract_rev:   1.2
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | CHECK | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS environment_management;

CREATE TABLE IF NOT EXISTS environment_management.tenant_projects (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    public_id VARCHAR(128) NOT NULL UNIQUE,
    tenant_id VARCHAR(128) NOT NULL,
    gcp_project_id VARCHAR(128) NOT NULL,
    parent_resource VARCHAR(128) NOT NULL DEFAULT '',
    billing_account_id VARCHAR(128) NOT NULL DEFAULT '',
    onboarding_mode VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL,
    enabled_apis JSONB NOT NULL DEFAULT '[]'::jsonb,
    error_message TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_projects_tenant_gcp_uq UNIQUE (tenant_id, gcp_project_id),
    CONSTRAINT em_projects_public_id_fmt_ck CHECK (public_id ~ '^tproj_[0-9a-f]{26}$'),
    CONSTRAINT em_projects_tenant_trimmed_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT em_projects_gcp_trimmed_ck CHECK (gcp_project_id <> '' AND gcp_project_id = btrim(gcp_project_id)),
    CONSTRAINT em_projects_mode_ck CHECK (onboarding_mode IN ('CREATE_NEW', 'ATTACH_EXISTING')),
    CONSTRAINT em_projects_status_ck CHECK (status IN ('PENDING', 'PROVISIONING', 'ACTIVE', 'FAILED')),
    CONSTRAINT em_projects_apis_json_ck CHECK (jsonb_typeof(enabled_apis) = 'array'),
    CONSTRAINT em_projects_version_pos_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_em_projects_tenant_status
    ON environment_management.tenant_projects (tenant_id, status);

CREATE TABLE IF NOT EXISTS environment_management.project_onboarding_transitions (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    tenant_id VARCHAR(128) NOT NULL,
    project_record_id VARCHAR(128) NOT NULL,
    from_status VARCHAR(32) NOT NULL,
    to_status VARCHAR(32) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_trans_project_fk FOREIGN KEY (project_record_id) REFERENCES environment_management.tenant_projects(id) ON DELETE CASCADE,
    CONSTRAINT em_trans_from_ck CHECK (from_status IN ('PENDING', 'PROVISIONING', 'ACTIVE', 'FAILED')),
    CONSTRAINT em_trans_to_ck CHECK (to_status IN ('PENDING', 'PROVISIONING', 'ACTIVE', 'FAILED'))
);

ALTER TABLE environment_management.tenant_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.project_onboarding_transitions ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS em_projects_tenant_isolation ON environment_management.tenant_projects;
CREATE POLICY em_projects_tenant_isolation ON environment_management.tenant_projects
    USING (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS em_trans_tenant_isolation ON environment_management.project_onboarding_transitions;
CREATE POLICY em_trans_tenant_isolation ON environment_management.project_onboarding_transitions
    USING (tenant_id = current_setting('app.current_tenant', true));

GRANT USAGE ON SCHEMA environment_management TO svc_environment_management;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA environment_management TO svc_environment_management;
