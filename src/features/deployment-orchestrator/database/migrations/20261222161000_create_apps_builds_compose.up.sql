-- migration:      20261222161000
-- description:    create deployment_orchestrator applications, app_environments, app_storage_volumes, builds, build_artifacts, application_deployments, execution_logs, deployment_events, compose_projects, and async_operations with FORCE RLS
-- author:         platform-core
-- date:           2026-12-22T16:10:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | FK_RESTRICT | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_orchestrator.applications (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    name VARCHAR(63) NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    source_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    owner_team VARCHAR(128) NOT NULL DEFAULT '',
    labels_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_apps_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_apps_tenant_name_uk UNIQUE (tenant_id, name),
    CONSTRAINT do_apps_id_fmt_ck CHECK (id ~ '^app_[0-9a-f]{26}$'),
    CONSTRAINT do_apps_name_fmt_ck CHECK (name ~ '^[a-z][a-z0-9-]{1,62}$'),
    CONSTRAINT do_apps_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT do_apps_status_ck CHECK (status IN ('ACTIVE', 'ARCHIVED', 'DELETING')),
    CONSTRAINT do_apps_version_ck CHECK (version >= 1)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.app_environments (
    tenant_id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    name VARCHAR(31) NOT NULL,
    target_json JSONB NOT NULL,
    target_type VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    current_deployment_id VARCHAR(128) NULL,
    requires_approval BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_app_envs_pk PRIMARY KEY (tenant_id, app_id, name),
    CONSTRAINT do_app_envs_app_fk FOREIGN KEY (tenant_id, app_id) REFERENCES deployment_orchestrator.applications(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_app_envs_name_fmt_ck CHECK (name ~ '^[a-z][a-z0-9-]{1,30}$'),
    CONSTRAINT do_app_envs_target_type_ck CHECK (target_type IN ('DOCKER', 'KUBERNETES')),
    CONSTRAINT do_app_envs_status_ck CHECK (status IN ('ACTIVE', 'PROVISIONING', 'FAILED')),
    CONSTRAINT do_app_envs_version_ck CHECK (version >= 1)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.app_storage_volumes (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    name VARCHAR(128) NOT NULL,
    volume_type VARCHAR(64) NOT NULL,
    mount_path VARCHAR(512) NOT NULL,
    size_bytes BIGINT NULL,
    host_or_cluster_id VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_app_volumes_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_app_volumes_app_fk FOREIGN KEY (tenant_id, app_id) REFERENCES deployment_orchestrator.applications(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_app_volumes_size_ck CHECK (size_bytes IS NULL OR size_bytes >= 0)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.builds (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL,
    trigger_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    dockerfile_path VARCHAR(512) NOT NULL DEFAULT '',
    context_dir VARCHAR(512) NOT NULL DEFAULT '',
    stages_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    image_ref_json JSONB NULL,
    registry_id VARCHAR(128) NULL,
    scan_json JSONB NULL,
    retry_of_build_id VARCHAR(128) NULL,
    failure_stage VARCHAR(32) NULL,
    failure_message TEXT NOT NULL DEFAULT '',
    build_args_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    tags_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ NULL,
    completed_at TIMESTAMPTZ NULL,
    CONSTRAINT do_builds_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_builds_app_fk FOREIGN KEY (tenant_id, app_id) REFERENCES deployment_orchestrator.applications(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_builds_id_fmt_ck CHECK (id ~ '^bld_[0-9a-f]{26}$'),
    CONSTRAINT do_builds_status_ck CHECK (status IN ('QUEUED', 'CHECKING_OUT', 'BUILDING', 'TESTING', 'SCANNING', 'PUSHING', 'SUCCEEDED', 'FAILED', 'CANCELLING', 'CANCELLED')),
    CONSTRAINT do_builds_version_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_do_builds_app_created
    ON deployment_orchestrator.builds (tenant_id, app_id, id);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.build_artifacts (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    build_id VARCHAR(128) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    name VARCHAR(255) NOT NULL,
    digest VARCHAR(128) NULL,
    size_bytes BIGINT NULL,
    location TEXT NOT NULL DEFAULT '',
    immutable BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_build_artifacts_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_build_artifacts_build_fk FOREIGN KEY (tenant_id, build_id) REFERENCES deployment_orchestrator.builds(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_build_artifacts_size_ck CHECK (size_bytes IS NULL OR size_bytes >= 0)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.application_deployments (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    target_json JSONB NOT NULL,
    image_json JSONB NOT NULL,
    runtime_json JSONB NOT NULL,
    strategy_json JSONB NOT NULL,
    status VARCHAR(32) NOT NULL,
    phases_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    failure_json JSONB NULL,
    rollback_json JSONB NULL,
    build_id VARCHAR(128) NULL,
    previous_deployment_id VARCHAR(128) NULL,
    reason TEXT NOT NULL DEFAULT '',
    requested_by_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ NULL,
    CONSTRAINT do_app_deployments_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_app_deployments_app_fk FOREIGN KEY (tenant_id, app_id) REFERENCES deployment_orchestrator.applications(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_app_deployments_id_fmt_ck CHECK (id ~ '^drun_[0-9a-f]{26}$'),
    CONSTRAINT do_app_deployments_status_ck CHECK (status IN ('PENDING', 'VALIDATING', 'PULLING_IMAGE', 'STARTING', 'HEALTH_CHECKING', 'SUCCEEDED', 'FAILED', 'CANCELLING', 'CANCELLED', 'ROLLING_BACK', 'ROLLED_BACK')),
    CONSTRAINT do_app_deployments_version_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_do_app_deployments_app_env
    ON deployment_orchestrator.application_deployments (tenant_id, app_id, environment, status, id);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.execution_logs (
    tenant_id VARCHAR(128) NOT NULL,
    resource_kind VARCHAR(32) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    sequence BIGINT NOT NULL,
    stage VARCHAR(64) NOT NULL DEFAULT '',
    stream VARCHAR(32) NOT NULL DEFAULT 'stdout',
    source VARCHAR(128) NOT NULL DEFAULT '',
    message TEXT NOT NULL,
    logged_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_exec_logs_pk PRIMARY KEY (tenant_id, resource_kind, resource_id, sequence),
    CONSTRAINT do_exec_logs_kind_ck CHECK (resource_kind IN ('BUILD', 'DEPLOYMENT', 'COMPOSE')),
    CONSTRAINT do_exec_logs_seq_ck CHECK (sequence >= 1)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.deployment_events (
    tenant_id VARCHAR(128) NOT NULL,
    deployment_id VARCHAR(128) NOT NULL,
    sequence BIGINT NOT NULL,
    id VARCHAR(128) NOT NULL,
    phase VARCHAR(64) NOT NULL DEFAULT '',
    severity VARCHAR(16) NOT NULL,
    message TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_deploy_events_pk PRIMARY KEY (tenant_id, deployment_id, sequence),
    CONSTRAINT do_deploy_events_dep_fk FOREIGN KEY (tenant_id, deployment_id) REFERENCES deployment_orchestrator.application_deployments(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_deploy_events_seq_ck CHECK (sequence >= 1)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.compose_projects (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    host_id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NULL,
    environment VARCHAR(31) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'DEFINED',
    file_json JSONB NOT NULL,
    services_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    revision BIGINT NOT NULL DEFAULT 1,
    last_operation_json JSONB NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_compose_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_compose_tenant_host_name_uk UNIQUE (tenant_id, host_id, name),
    CONSTRAINT do_compose_id_fmt_ck CHECK (id ~ '^cmp_[0-9a-f]{26}$'),
    CONSTRAINT do_compose_status_ck CHECK (status IN ('DEFINED', 'VALIDATING', 'DEPLOYING', 'UP', 'DOWN', 'DEGRADED', 'FAILED')),
    CONSTRAINT do_compose_revision_ck CHECK (revision >= 1),
    CONSTRAINT do_compose_version_ck CHECK (version >= 1)
);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.async_operations (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    kind VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL,
    resource_type VARCHAR(64) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    status_url TEXT NOT NULL,
    error_json JSONB NULL,
    trace_id VARCHAR(128) NOT NULL DEFAULT '',
    request_id VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ NULL,
    CONSTRAINT do_async_ops_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_async_ops_status_ck CHECK (status IN ('ACCEPTED', 'RUNNING', 'SUCCEEDED', 'FAILED', 'CANCELLED'))
);

DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'applications', 'app_environments', 'app_storage_volumes',
        'builds', 'build_artifacts', 'application_deployments',
        'execution_logs', 'deployment_events', 'compose_projects',
        'async_operations'
    ] LOOP
        EXECUTE format('ALTER TABLE deployment_orchestrator.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE deployment_orchestrator.%I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON deployment_orchestrator.%I', tbl || '_tenant_isolation', tbl);
        EXECUTE format(
            $p$CREATE POLICY %I ON deployment_orchestrator.%I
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
        EXECUTE format('REVOKE ALL ON deployment_orchestrator.%I FROM PUBLIC', tbl);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON deployment_orchestrator.%I TO svc_deployment_orchestrator', tbl);
        EXECUTE format('GRANT SELECT ON deployment_orchestrator.%I TO svc_platform_worker', tbl);
    END LOOP;
END $$;
