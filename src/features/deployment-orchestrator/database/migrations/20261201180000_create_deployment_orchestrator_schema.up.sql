-- migration:      20261201180000
-- description:    create deployment_orchestrator schema, deployment_runs, and transition ledger per Data Contract v2.0
-- author:         platform-core
-- date:           2026-12-01T18:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         durable deployment orchestration run tracking and state-transition ledger
-- entity:         deployment_orchestrator
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | CHECK | RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS deployment_orchestrator;

CREATE TABLE IF NOT EXISTS deployment_orchestrator.deployment_runs (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(128) NOT NULL,
    namespace VARCHAR(128) NOT NULL,
    environment VARCHAR(64) NOT NULL,
    image_repository VARCHAR(255) NOT NULL,
    image_digest VARCHAR(128) NOT NULL,
    port INTEGER NOT NULL DEFAULT 8080,
    replicas INTEGER NOT NULL DEFAULT 1,
    strategy VARCHAR(32) NOT NULL DEFAULT 'rolling',
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    endpoint_url TEXT NOT NULL DEFAULT '',
    failure_reason TEXT NOT NULL DEFAULT '',
    stages_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_runs_pk PRIMARY KEY (id),
    CONSTRAINT do_runs_tenant_id_uq UNIQUE (tenant_id, id),
    CONSTRAINT do_runs_id_fmt_ck CHECK (id ~ '^drun_[0-9a-f]{26}$'),
    CONSTRAINT do_runs_tenant_trimmed_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT do_runs_service_trimmed_ck CHECK (service_name <> '' AND service_name = btrim(service_name)),
    CONSTRAINT do_runs_ns_trimmed_ck CHECK (namespace <> '' AND namespace = btrim(namespace)),
    CONSTRAINT do_runs_env_trimmed_ck CHECK (environment <> '' AND environment = btrim(environment)),
    CONSTRAINT do_runs_digest_sha256_ck CHECK (image_digest ~ '^sha256:[0-9a-f]{64}$'),
    CONSTRAINT do_runs_port_ck CHECK (port >= 1 AND port <= 65535),
    CONSTRAINT do_runs_replicas_ck CHECK (replicas >= 1),
    CONSTRAINT do_runs_status_ck CHECK (status IN ('PENDING', 'CHECKING_GATES', 'PROVISIONING', 'DEPLOYING', 'READY', 'BLOCKED', 'FAILED')),
    CONSTRAINT do_runs_version_pos_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_do_runs_tenant_created
    ON deployment_orchestrator.deployment_runs (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.deployment_run_transitions (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    run_id VARCHAR(128) NOT NULL,
    from_status VARCHAR(32) NOT NULL,
    to_status VARCHAR(32) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_trans_pk PRIMARY KEY (id),
    CONSTRAINT do_trans_run_fk FOREIGN KEY (tenant_id, run_id) REFERENCES deployment_orchestrator.deployment_runs(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT do_trans_from_ck CHECK (from_status IN ('PENDING', 'CHECKING_GATES', 'PROVISIONING', 'DEPLOYING', 'READY', 'BLOCKED', 'FAILED')),
    CONSTRAINT do_trans_to_ck CHECK (to_status IN ('PENDING', 'CHECKING_GATES', 'PROVISIONING', 'DEPLOYING', 'READY', 'BLOCKED', 'FAILED'))
);

CREATE INDEX IF NOT EXISTS idx_do_trans_run_id
    ON deployment_orchestrator.deployment_run_transitions (tenant_id, run_id, created_at ASC);

ALTER TABLE deployment_orchestrator.deployment_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.deployment_runs FORCE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.deployment_run_transitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.deployment_run_transitions FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS do_runs_tenant_isolation ON deployment_orchestrator.deployment_runs;
CREATE POLICY do_runs_tenant_isolation ON deployment_orchestrator.deployment_runs
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS do_trans_tenant_isolation ON deployment_orchestrator.deployment_run_transitions;
CREATE POLICY do_trans_tenant_isolation ON deployment_orchestrator.deployment_run_transitions
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_deployment_orchestrator') THEN
        GRANT USAGE ON SCHEMA deployment_orchestrator TO svc_deployment_orchestrator;
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.deployment_runs TO svc_deployment_orchestrator;
        GRANT SELECT, INSERT ON deployment_orchestrator.deployment_run_transitions TO svc_deployment_orchestrator;
    END IF;
END $$;
