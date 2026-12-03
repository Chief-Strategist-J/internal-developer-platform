-- migration:      20261203170000
-- description:    create environment_management registry, flow, promotion, preview, and access tables
-- author:         platform-core
-- date:           2026-12-03T17:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         Registry-driven multi-region environment lifecycle, flows, promotions, and PAM access
-- entity:         environment_management
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | CHECK | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS environment_management;

CREATE TABLE IF NOT EXISTS environment_management.env_classes (
    id VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    folder_id VARCHAR(256) NOT NULL,
    allowed_regions JSONB NOT NULL DEFAULT '[]'::jsonb,
    perimeter_id VARCHAR(256) NOT NULL,
    shared_vpc_host_by_region JSONB NOT NULL DEFAULT '{}'::jsonb,
    approver_roles JSONB NOT NULL DEFAULT '[]'::jsonb,
    freeze_calendar_ref VARCHAR(256) NOT NULL DEFAULT '',
    ttl_max_seconds BIGINT,
    data_policy VARCHAR(64) NOT NULL DEFAULT 'synthetic-only',
    guardrail_bundle_version VARCHAR(64) NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_env_classes_pk PRIMARY KEY (id),
    CONSTRAINT em_env_classes_name_uq UNIQUE (name),
    CONSTRAINT em_env_classes_id_ck CHECK (id <> ''),
    CONSTRAINT em_env_classes_regions_ck CHECK (jsonb_typeof(allowed_regions) = 'array'),
    CONSTRAINT em_env_classes_version_ck CHECK (version >= 1)
);

CREATE TABLE IF NOT EXISTS environment_management.env_types (
    id VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    class_ref VARCHAR(128) NOT NULL,
    promotion_from JSONB NOT NULL DEFAULT '[]'::jsonb,
    gates JSONB NOT NULL DEFAULT '[]'::jsonb,
    version INTEGER NOT NULL DEFAULT 1,
    effective_from TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_env_types_pk PRIMARY KEY (id),
    CONSTRAINT em_env_types_name_uq UNIQUE (name),
    CONSTRAINT em_env_types_class_fk FOREIGN KEY (class_ref) REFERENCES environment_management.env_classes(id),
    CONSTRAINT em_env_types_version_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_em_env_types_class_ref
    ON environment_management.env_types (class_ref);

CREATE TABLE IF NOT EXISTS environment_management.environments (
    env_uid VARCHAR(128) NOT NULL,
    tenant_ref VARCHAR(128) NOT NULL,
    app_ref VARCHAR(128) NOT NULL,
    type_ref VARCHAR(128) NOT NULL,
    class_ref VARCHAR(128) NOT NULL,
    mode VARCHAR(32) NOT NULL,
    regions JSONB NOT NULL DEFAULT '[]'::jsonb,
    project_ids JSONB NOT NULL DEFAULT '{}'::jsonb,
    identities JSONB NOT NULL DEFAULT '{}'::jsonb,
    state VARCHAR(32) NOT NULL,
    reap_at TIMESTAMPTZ,
    audit_findings JSONB NOT NULL DEFAULT '[]'::jsonb,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_environments_pk PRIMARY KEY (env_uid),
    CONSTRAINT em_environments_type_fk FOREIGN KEY (type_ref) REFERENCES environment_management.env_types(id),
    CONSTRAINT em_environments_class_fk FOREIGN KEY (class_ref) REFERENCES environment_management.env_classes(id),
    CONSTRAINT em_environments_mode_ck CHECK (mode IN ('create', 'adopt')),
    CONSTRAINT em_environments_version_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_em_environments_tenant_class ON environment_management.environments (tenant_ref, class_ref);
CREATE INDEX IF NOT EXISTS idx_em_environments_state ON environment_management.environments (state);
CREATE INDEX IF NOT EXISTS idx_em_environments_type_ref ON environment_management.environments (type_ref);
CREATE INDEX IF NOT EXISTS idx_em_environments_class_ref ON environment_management.environments (class_ref);

CREATE TABLE IF NOT EXISTS environment_management.ephemeral_previews (
    id VARCHAR(128) NOT NULL,
    tenant_ref VARCHAR(128) NOT NULL,
    app_ref VARCHAR(128) NOT NULL,
    pr_ref VARCHAR(128) NOT NULL,
    env_uid VARCHAR(128) NOT NULL,
    ttl_seconds BIGINT NOT NULL,
    reap_at TIMESTAMPTZ NOT NULL,
    state VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_previews_pk PRIMARY KEY (id),
    CONSTRAINT em_previews_tenant_app_pr_uq UNIQUE (tenant_ref, app_ref, pr_ref),
    CONSTRAINT em_previews_env_fk FOREIGN KEY (env_uid) REFERENCES environment_management.environments(env_uid),
    CONSTRAINT em_previews_ttl_pos_ck CHECK (ttl_seconds > 0)
);

CREATE INDEX IF NOT EXISTS idx_em_previews_env_uid ON environment_management.ephemeral_previews (env_uid);

CREATE TABLE IF NOT EXISTS environment_management.cross_env_flows (
    id VARCHAR(128) NOT NULL,
    source_env VARCHAR(128) NOT NULL,
    target_env VARCHAR(128) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    services JSONB NOT NULL DEFAULT '[]'::jsonb,
    methods JSONB NOT NULL DEFAULT '[]'::jsonb,
    identities JSONB NOT NULL DEFAULT '[]'::jsonb,
    direction VARCHAR(32) NOT NULL,
    state VARCHAR(32) NOT NULL,
    approver VARCHAR(256) NOT NULL DEFAULT '',
    approved_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_flows_pk PRIMARY KEY (id),
    CONSTRAINT em_flows_source_fk FOREIGN KEY (source_env) REFERENCES environment_management.environments(env_uid),
    CONSTRAINT em_flows_target_fk FOREIGN KEY (target_env) REFERENCES environment_management.environments(env_uid)
);

CREATE INDEX IF NOT EXISTS idx_em_flows_source_env ON environment_management.cross_env_flows (source_env);
CREATE INDEX IF NOT EXISTS idx_em_flows_target_env ON environment_management.cross_env_flows (target_env);

CREATE TABLE IF NOT EXISTS environment_management.promotions (
    id VARCHAR(128) NOT NULL,
    target_env VARCHAR(128) NOT NULL,
    source_env VARCHAR(128) NOT NULL,
    digest VARCHAR(256) NOT NULL,
    plan_hash VARCHAR(256) NOT NULL,
    requester VARCHAR(256) NOT NULL,
    approver VARCHAR(256) NOT NULL DEFAULT '',
    state VARCHAR(32) NOT NULL,
    gates_status JSONB NOT NULL DEFAULT '{}'::jsonb,
    rollout_status VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_promotions_pk PRIMARY KEY (id),
    CONSTRAINT em_promotions_target_fk FOREIGN KEY (target_env) REFERENCES environment_management.environments(env_uid),
    CONSTRAINT em_promotions_source_fk FOREIGN KEY (source_env) REFERENCES environment_management.environments(env_uid)
);

CREATE INDEX IF NOT EXISTS idx_em_promotions_target_env ON environment_management.promotions (target_env);
CREATE INDEX IF NOT EXISTS idx_em_promotions_source_env ON environment_management.promotions (source_env);

CREATE TABLE IF NOT EXISTS environment_management.access_requests (
    id VARCHAR(128) NOT NULL,
    env_uid VARCHAR(128) NOT NULL,
    requester VARCHAR(256) NOT NULL,
    role VARCHAR(256) NOT NULL,
    justification TEXT NOT NULL,
    duration_seconds BIGINT NOT NULL,
    state VARCHAR(32) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_access_requests_pk PRIMARY KEY (id),
    CONSTRAINT em_access_requests_env_fk FOREIGN KEY (env_uid) REFERENCES environment_management.environments(env_uid),
    CONSTRAINT em_access_requests_dur_ck CHECK (duration_seconds > 0)
);

CREATE INDEX IF NOT EXISTS idx_em_access_requests_env_uid ON environment_management.access_requests (env_uid);

CREATE TABLE IF NOT EXISTS environment_management.retired_project_ids (
    project_id VARCHAR(128) NOT NULL,
    retired_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_retired_project_ids_pk PRIMARY KEY (project_id)
);

ALTER TABLE environment_management.environments ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.ephemeral_previews ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS em_environments_tenant_isolation ON environment_management.environments;
CREATE POLICY em_environments_tenant_isolation ON environment_management.environments
    USING (tenant_ref = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS em_previews_tenant_isolation ON environment_management.ephemeral_previews;
CREATE POLICY em_previews_tenant_isolation ON environment_management.ephemeral_previews
    USING (tenant_ref = current_setting('app.current_tenant', true));

GRANT USAGE ON SCHEMA environment_management TO svc_environment_management;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA environment_management TO svc_environment_management;
