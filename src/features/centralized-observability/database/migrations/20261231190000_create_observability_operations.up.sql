-- migration:      20261231190000
-- description:    create centralized_observability operation resources and health check results with FORCE row level security
-- author:         platform-core
-- date:           2026-12-31T19:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new tables only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         ROLE | TABLE | INDEX | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_centralized_observability_worker') THEN
        CREATE ROLE svc_centralized_observability_worker NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT svc_centralized_observability, svc_centralized_observability_worker TO idp_app;
    END IF;
END $$;

GRANT USAGE ON SCHEMA centralized_observability TO svc_centralized_observability_worker;

CREATE TABLE IF NOT EXISTS centralized_observability.operation_resources (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    kind VARCHAR(32) NOT NULL,
    body JSONB NOT NULL,
    status JSONB NOT NULL DEFAULT '{}'::jsonb,
    next_run_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT operation_resources_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT operation_resources_tenant_fk FOREIGN KEY (tenant_id) REFERENCES centralized_observability.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT operation_resources_kind_ck CHECK (kind IN ('log_source', 'health_check', 'investigation', 'delete_plan', 'retention')),
    CONSTRAINT operation_resources_body_ck CHECK (jsonb_typeof(body) = 'object'),
    CONSTRAINT operation_resources_status_ck CHECK (jsonb_typeof(status) = 'object'),
    CONSTRAINT operation_resources_version_ck CHECK (version >= 1)
);

CREATE INDEX IF NOT EXISTS idx_operation_resources_page
    ON centralized_observability.operation_resources (tenant_id, kind, id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_operation_resources_due
    ON centralized_observability.operation_resources (next_run_at)
    WHERE next_run_at IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS centralized_observability.health_check_results (
    tenant_id VARCHAR(128) NOT NULL,
    check_id UUID NOT NULL,
    id UUID NOT NULL,
    checked_at TIMESTAMPTZ NOT NULL,
    success BOOLEAN NOT NULL,
    duration_seconds DOUBLE PRECISION NOT NULL,
    CONSTRAINT health_check_results_pk PRIMARY KEY (tenant_id, check_id, id),
    CONSTRAINT health_check_results_check_fk FOREIGN KEY (tenant_id, check_id)
        REFERENCES centralized_observability.operation_resources (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT health_check_results_duration_ck CHECK (duration_seconds >= 0)
);

ALTER TABLE centralized_observability.operation_resources ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.operation_resources FORCE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.health_check_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.health_check_results FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS operation_resources_tenant ON centralized_observability.operation_resources;
CREATE POLICY operation_resources_tenant ON centralized_observability.operation_resources
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

DROP POLICY IF EXISTS operation_resources_worker_select ON centralized_observability.operation_resources;
CREATE POLICY operation_resources_worker_select ON centralized_observability.operation_resources
    FOR SELECT TO svc_centralized_observability_worker USING (true);

DROP POLICY IF EXISTS operation_resources_worker_claim ON centralized_observability.operation_resources;
CREATE POLICY operation_resources_worker_claim ON centralized_observability.operation_resources
    FOR UPDATE TO svc_centralized_observability_worker USING (true) WITH CHECK (true);

DROP POLICY IF EXISTS health_check_results_tenant ON centralized_observability.health_check_results;
CREATE POLICY health_check_results_tenant ON centralized_observability.health_check_results
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON centralized_observability.operation_resources, centralized_observability.health_check_results FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON centralized_observability.operation_resources TO svc_centralized_observability;
GRANT SELECT, INSERT, DELETE ON centralized_observability.health_check_results TO svc_centralized_observability;
GRANT SELECT ON centralized_observability.operation_resources TO svc_centralized_observability_worker;
GRANT UPDATE (next_run_at) ON centralized_observability.operation_resources TO svc_centralized_observability_worker;
