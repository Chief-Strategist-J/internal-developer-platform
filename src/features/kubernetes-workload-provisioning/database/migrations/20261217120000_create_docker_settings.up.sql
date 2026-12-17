-- migration:      20261217120000
-- description:    create kubernetes_workload_provisioning.docker_settings per-tenant Docker setting overrides with optimistic version and FORCE row level security
-- author:         platform-core
-- date:           2026-12-17T12:00:00Z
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

CREATE TABLE IF NOT EXISTS kubernetes_workload_provisioning.docker_settings (
    tenant_id VARCHAR(128) NOT NULL,
    request_timeout_seconds INTEGER NULL,
    pull_timeout_seconds INTEGER NULL,
    default_log_tail INTEGER NULL,
    max_log_tail INTEGER NULL,
    app_id_label_key VARCHAR(128) NULL,
    deployment_id_label_key VARCHAR(128) NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT docker_settings_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT docker_settings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT docker_settings_request_timeout_ck CHECK (request_timeout_seconds IS NULL OR request_timeout_seconds >= 1),
    CONSTRAINT docker_settings_pull_timeout_ck CHECK (pull_timeout_seconds IS NULL OR pull_timeout_seconds >= 1),
    CONSTRAINT docker_settings_default_log_tail_ck CHECK (default_log_tail IS NULL OR default_log_tail >= 1),
    CONSTRAINT docker_settings_max_log_tail_ck CHECK (max_log_tail IS NULL OR max_log_tail >= 1),
    CONSTRAINT docker_settings_app_label_ck CHECK (app_id_label_key IS NULL OR app_id_label_key = btrim(app_id_label_key) AND app_id_label_key <> ''),
    CONSTRAINT docker_settings_deployment_label_ck CHECK (deployment_id_label_key IS NULL OR deployment_id_label_key = btrim(deployment_id_label_key) AND deployment_id_label_key <> ''),
    CONSTRAINT docker_settings_version_ck CHECK (version >= 1)
);

ALTER TABLE kubernetes_workload_provisioning.docker_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE kubernetes_workload_provisioning.docker_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS docker_settings_tenant_isolation ON kubernetes_workload_provisioning.docker_settings;
CREATE POLICY docker_settings_tenant_isolation ON kubernetes_workload_provisioning.docker_settings
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON kubernetes_workload_provisioning.docker_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON kubernetes_workload_provisioning.docker_settings TO svc_workload_provisioning;
