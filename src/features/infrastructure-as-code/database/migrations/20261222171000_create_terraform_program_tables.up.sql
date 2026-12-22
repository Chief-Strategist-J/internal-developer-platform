SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS infrastructure_as_code.cloud_connections (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    name VARCHAR(64) NOT NULL,
    provider VARCHAR(16) NOT NULL,
    auth_type VARCHAR(48) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING_VALIDATION',
    account_id VARCHAR(32) NOT NULL DEFAULT '',
    role_arn VARCHAR(512) NOT NULL DEFAULT '',
    external_id_ref VARCHAR(512) NOT NULL DEFAULT '',
    gcp_project_id VARCHAR(64) NOT NULL DEFAULT '',
    service_account VARCHAR(255) NOT NULL DEFAULT '',
    credential_ref VARCHAR(512) NOT NULL DEFAULT '',
    default_region VARCHAR(64) NOT NULL,
    allowed_regions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    identity_json JSONB NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_validated_at TIMESTAMPTZ NULL,
    CONSTRAINT iac_conn_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_conn_provider_ck CHECK (provider IN ('AWS', 'GCP')),
    CONSTRAINT iac_conn_status_ck CHECK (status IN ('PENDING_VALIDATION', 'CONNECTED', 'INVALID', 'DISCONNECTED'))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.terraform_modules (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    provider VARCHAR(16) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    source VARCHAR(512) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'PUBLISHED',
    latest_version VARCHAR(64) NOT NULL DEFAULT '1.0.0',
    versions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_tf_mod_pk PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.infrastructure_templates (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    tenant_scope VARCHAR(32) NOT NULL DEFAULT 'TENANT',
    name VARCHAR(64) NOT NULL,
    display_name VARCHAR(128) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    provider VARCHAR(16) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    module_id VARCHAR(128) NOT NULL,
    default_version VARCHAR(64) NOT NULL DEFAULT '1.0.0',
    latest_version VARCHAR(64) NOT NULL DEFAULT '1.0.0',
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    labels_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    inputs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    outputs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    terraform_req_ver VARCHAR(64) NOT NULL DEFAULT '>= 1.5.0',
    provider_reqs_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_tpl_pk PRIMARY KEY (tenant_id, id)
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.infrastructure_projects (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    name VARCHAR(64) NOT NULL,
    slug VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    owner_team VARCHAR(128) NOT NULL,
    cost_center VARCHAR(64) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    labels_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    archived_at TIMESTAMPTZ NULL,
    CONSTRAINT iac_proj_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_proj_slug_uk UNIQUE (tenant_id, slug),
    CONSTRAINT iac_proj_status_ck CHECK (status IN ('ACTIVE', 'ARCHIVED'))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.infrastructure_environments (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    name VARCHAR(64) NOT NULL,
    tier VARCHAR(32) NOT NULL,
    connection_id VARCHAR(128) NOT NULL,
    default_region VARCHAR(64) NOT NULL,
    approvals_required BOOLEAN NOT NULL DEFAULT FALSE,
    em_uid VARCHAR(128) NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_env_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_env_proj_fk FOREIGN KEY (tenant_id, project_id) REFERENCES infrastructure_as_code.infrastructure_projects(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT iac_env_conn_fk FOREIGN KEY (tenant_id, connection_id) REFERENCES infrastructure_as_code.cloud_connections(tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.terraform_workspaces (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    environment_id VARCHAR(128) NOT NULL,
    name VARCHAR(64) NOT NULL,
    template_id VARCHAR(128) NOT NULL DEFAULT '',
    template_version VARCHAR(64) NOT NULL DEFAULT '',
    repository_id VARCHAR(128) NOT NULL DEFAULT '',
    repo_ref VARCHAR(255) NOT NULL DEFAULT '',
    working_dir VARCHAR(512) NOT NULL DEFAULT '',
    connection_id VARCHAR(128) NOT NULL,
    provider VARCHAR(16) NOT NULL,
    region VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'READY',
    active_run_id VARCHAR(128) NOT NULL DEFAULT '',
    config_version_id VARCHAR(128) NOT NULL DEFAULT '',
    state_version INTEGER NOT NULL DEFAULT 0,
    current_plan_id VARCHAR(128) NOT NULL DEFAULT '',
    reconcile_required BOOLEAN NOT NULL DEFAULT FALSE,
    drift_detection_json JSONB NOT NULL DEFAULT '{"enabled":false,"intervalHours":24}'::jsonb,
    terraform_version VARCHAR(32) NOT NULL DEFAULT '1.9.0',
    state_meta_json JSONB NULL,
    outputs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    labels_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    archived_at TIMESTAMPTZ NULL,
    CONSTRAINT iac_ws_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_ws_env_fk FOREIGN KEY (tenant_id, environment_id) REFERENCES infrastructure_as_code.infrastructure_environments(tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.workspace_variables (
    tenant_id VARCHAR(128) NOT NULL,
    workspace_id VARCHAR(128) NOT NULL,
    var_key VARCHAR(128) NOT NULL,
    value_type VARCHAR(32) NOT NULL DEFAULT 'STRING',
    sensitive BOOLEAN NOT NULL DEFAULT FALSE,
    plain_value TEXT NULL,
    secret_ref VARCHAR(512) NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by VARCHAR(128) NOT NULL DEFAULT '',
    CONSTRAINT iac_ws_vars_pk PRIMARY KEY (tenant_id, workspace_id, var_key),
    CONSTRAINT iac_ws_vars_ws_fk FOREIGN KEY (tenant_id, workspace_id) REFERENCES infrastructure_as_code.terraform_workspaces(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT iac_ws_vars_no_plaintext_secret_ck CHECK (NOT sensitive OR plain_value IS NULL)
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.terraform_plans (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    run_id VARCHAR(128) NOT NULL,
    workspace_id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    kind VARCHAR(32) NOT NULL DEFAULT 'APPLY',
    operation VARCHAR(32) NOT NULL DEFAULT 'CREATE_UPDATE',
    status VARCHAR(32) NOT NULL DEFAULT 'GENERATED',
    summary_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    changes_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    approval_required BOOLEAN NOT NULL DEFAULT FALSE,
    approval_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    policy_check_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    bindings_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    destructive BOOLEAN NOT NULL DEFAULT FALSE,
    cost_estimate_json JSONB NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    superseded_by_plan_id VARCHAR(128) NOT NULL DEFAULT '',
    applied_run_id VARCHAR(128) NOT NULL DEFAULT '',
    requested_by VARCHAR(128) NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_plan_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_plan_ws_fk FOREIGN KEY (tenant_id, workspace_id) REFERENCES infrastructure_as_code.terraform_workspaces(tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.terraform_program_runs (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    workspace_id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    run_type VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL,
    plan_id VARCHAR(128) NOT NULL DEFAULT '',
    config_version_id VARCHAR(128) NOT NULL DEFAULT '',
    state_version_before INTEGER NULL,
    state_version_after INTEGER NULL,
    trigger_source VARCHAR(32) NOT NULL DEFAULT 'API',
    initiated_by VARCHAR(128) NOT NULL DEFAULT '',
    attempt INTEGER NOT NULL DEFAULT 1,
    retry_of_run_id VARCHAR(128) NOT NULL DEFAULT '',
    failure_json JSONB NULL,
    applied_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0,
    logs_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    events_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    queued_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ NULL,
    finished_at TIMESTAMPTZ NULL,
    cancel_requested_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT iac_prog_run_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_prog_run_ws_fk FOREIGN KEY (tenant_id, workspace_id) REFERENCES infrastructure_as_code.terraform_workspaces(tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.drift_reports (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    workspace_id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    run_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL,
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    drifted_count INTEGER NOT NULL DEFAULT 0,
    items_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    reconcile_plan_id VARCHAR(128) NOT NULL DEFAULT '',
    reconciled_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT iac_drift_rep_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_drift_rep_ws_fk FOREIGN KEY (tenant_id, workspace_id) REFERENCES infrastructure_as_code.terraform_workspaces(tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.infrastructure_targets (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    environment_id VARCHAR(128) NOT NULL,
    project_id VARCHAR(128) NOT NULL,
    provider VARCHAR(16) NOT NULL,
    target_type VARCHAR(32) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    cluster_id VARCHAR(128) NOT NULL DEFAULT '',
    namespace VARCHAR(128) NOT NULL DEFAULT '',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_by VARCHAR(128) NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_targets_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_targets_env_fk FOREIGN KEY (tenant_id, environment_id) REFERENCES infrastructure_as_code.infrastructure_environments(tenant_id, id) ON DELETE RESTRICT
);

DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'cloud_connections', 'terraform_modules', 'infrastructure_templates',
        'infrastructure_projects', 'infrastructure_environments', 'terraform_workspaces',
        'workspace_variables', 'terraform_plans', 'terraform_program_runs',
        'drift_reports', 'infrastructure_targets'
    ] LOOP
        EXECUTE format('ALTER TABLE infrastructure_as_code.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE infrastructure_as_code.%I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON infrastructure_as_code.%I', tbl || '_tenant_isolation', tbl);
        EXECUTE format(
            $p$CREATE POLICY %I ON infrastructure_as_code.%I
               USING (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
                   OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'))
               )
               WITH CHECK (
                   tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')
                   OR tenant_id = NULLIF(current_setting('app.current_tenant', true), '')
               )$p$,
            tbl || '_tenant_isolation', tbl
        );
        EXECUTE format('REVOKE ALL ON infrastructure_as_code.%I FROM PUBLIC', tbl);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON infrastructure_as_code.%I TO svc_infrastructure_as_code', tbl);
        EXECUTE format('GRANT SELECT ON infrastructure_as_code.%I TO svc_platform_worker', tbl);
    END LOOP;
END $$;
