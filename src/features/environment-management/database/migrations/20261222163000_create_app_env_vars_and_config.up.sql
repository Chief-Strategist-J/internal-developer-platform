-- migration:      20261222163000
-- description:    create environment_management app_env_states and app_env_variables with FORCE RLS and secret-storage guard
-- author:         platform-core
-- date:           2026-12-22T16:30:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: LOW
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | CHECK | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS environment_management.app_env_states (
    tenant_id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    revision BIGINT NOT NULL DEFAULT 0,
    pending_redeploy BOOLEAN NOT NULL DEFAULT FALSE,
    config_revision BIGINT NOT NULL DEFAULT 0,
    runtime_json JSONB NULL,
    requires_approval BOOLEAN NOT NULL DEFAULT FALSE,
    auto_rollback_on_failure BOOLEAN NOT NULL DEFAULT FALSE,
    feature_flags_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_by VARCHAR(128) NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_app_env_states_pk PRIMARY KEY (tenant_id, app_id, environment),
    CONSTRAINT em_app_env_states_app_ck CHECK (app_id ~ '^app_[0-9a-f]{26}$'),
    CONSTRAINT em_app_env_states_env_ck CHECK (environment ~ '^[a-z][a-z0-9-]{1,30}$'),
    CONSTRAINT em_app_env_states_rev_ck CHECK (revision >= 0 AND config_revision >= 0)
);

CREATE TABLE IF NOT EXISTS environment_management.app_env_variables (
    tenant_id VARCHAR(128) NOT NULL,
    app_id VARCHAR(128) NOT NULL,
    environment VARCHAR(31) NOT NULL,
    var_key VARCHAR(128) NOT NULL,
    is_secret BOOLEAN NOT NULL DEFAULT FALSE,
    plain_value TEXT NULL,
    secret_ref VARCHAR(512) NULL,
    masked BOOLEAN NOT NULL DEFAULT FALSE,
    source VARCHAR(32) NOT NULL DEFAULT 'USER',
    updated_by VARCHAR(128) NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_app_env_vars_pk PRIMARY KEY (tenant_id, app_id, environment, var_key),
    CONSTRAINT em_app_env_vars_state_fk FOREIGN KEY (tenant_id, app_id, environment) REFERENCES environment_management.app_env_states(tenant_id, app_id, environment) ON DELETE RESTRICT,
    CONSTRAINT em_app_env_vars_key_ck CHECK (var_key ~ '^[A-Za-z_][A-Za-z0-9_]{0,127}$'),
    CONSTRAINT em_app_env_vars_no_plaintext_secret_ck CHECK (NOT is_secret OR plain_value IS NULL),
    CONSTRAINT em_app_env_vars_source_ck CHECK (source IN ('USER', 'PLATFORM_INJECTED'))
);

DO $$
DECLARE
    tbl TEXT;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['app_env_states', 'app_env_variables'] LOOP
        EXECUTE format('ALTER TABLE environment_management.%I ENABLE ROW LEVEL SECURITY', tbl);
        EXECUTE format('ALTER TABLE environment_management.%I FORCE ROW LEVEL SECURITY', tbl);
        EXECUTE format('DROP POLICY IF EXISTS %I ON environment_management.%I', tbl || '_tenant_isolation', tbl);
        EXECUTE format(
            $p$CREATE POLICY %I ON environment_management.%I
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
        EXECUTE format('REVOKE ALL ON environment_management.%I FROM PUBLIC', tbl);
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON environment_management.%I TO svc_environment_management', tbl);
        EXECUTE format('GRANT SELECT ON environment_management.%I TO svc_platform_worker', tbl);
    END LOOP;
END $$;
