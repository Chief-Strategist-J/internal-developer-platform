-- migration:      20261209090000
-- description:    create infrastructure_as_code schema, tenant-scoped ledgers, outbox and FORCE RLS per Data Contract v2.0
-- author:         platform-core
-- date:           2026-12-09T09:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE SCHEMA and new tables only; zero contention on existing relations
-- replica_impact: negligible (empty tables and metadata DDL only)
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         durable tenant-scoped ledger for the multi-cloud IaC pipeline with FORCE RLS and a transactional outbox
-- entity:         infrastructure_as_code.runs, stacks, resources, tenant_settings, savings, drift_findings, state_versions, outbox
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         SCHEMA | TABLE | CHECK | INDEX | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_infrastructure_as_code') THEN
        CREATE ROLE svc_infrastructure_as_code NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
    END IF;
END
$$;

CREATE SCHEMA IF NOT EXISTS infrastructure_as_code;

CREATE TABLE IF NOT EXISTS infrastructure_as_code.runs (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    requester_id VARCHAR(128) NOT NULL,
    cloud VARCHAR(16) NOT NULL,
    stack_key VARCHAR(512) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'REQUESTED',
    idempotency_key VARCHAR(256) NOT NULL DEFAULT '',
    request_hash VARCHAR(128) NOT NULL DEFAULT '',
    doc JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_runs_cloud_ck CHECK (cloud IN ('aws', 'gcp')),
    CONSTRAINT iac_runs_status_ck CHECK (status IN ('REQUESTED','GENERATING','PLANNING','AWAITING_APPROVAL','APPROVED','APPLYING','VERIFYING','SUCCEEDED','PARTIAL','FAILED','BLOCKED','CANCELLED')),
    CONSTRAINT iac_runs_public_id_ck CHECK (public_id = id),
    CONSTRAINT iac_runs_version_ck CHECK (version >= 1),
    CONSTRAINT iac_runs_public_id_uq UNIQUE (tenant_id, public_id),
    CONSTRAINT iac_runs_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_runs_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.stacks (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    cloud VARCHAR(16) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
    lock_run_id VARCHAR(128) NOT NULL DEFAULT '',
    locked_at TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
    state_hash VARCHAR(128) NOT NULL DEFAULT '',
    lineage VARCHAR(256) NOT NULL DEFAULT '',
    resource_count INTEGER NOT NULL DEFAULT 0,
    serial BIGINT NOT NULL DEFAULT 0,
    last_drift_at TIMESTAMPTZ NOT NULL DEFAULT 'epoch',
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT iac_stacks_status_ck CHECK (status IN ('ACTIVE', 'FROZEN')),
    CONSTRAINT iac_stacks_count_ck CHECK (resource_count >= 0),
    CONSTRAINT iac_stacks_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_stacks_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.resources (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    stack_key VARCHAR(512) NOT NULL,
    cloud VARCHAR(16) NOT NULL,
    env VARCHAR(64) NOT NULL,
    module VARCHAR(128) NOT NULL,
    data_bearing BOOLEAN NOT NULL,
    monthly NUMERIC(14,2) NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
    expires_at TIMESTAMPTZ,
    doc JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT iac_resources_status_ck CHECK (status IN ('ACTIVE', 'DESTROYED')),
    CONSTRAINT iac_resources_public_id_ck CHECK (public_id = id),
    CONSTRAINT iac_resources_monthly_ck CHECK (monthly >= 0),
    CONSTRAINT iac_resources_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_resources_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.tenant_settings (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    budget_usd NUMERIC(14,2) NOT NULL,
    change_threshold_usd NUMERIC(14,2) NOT NULL,
    updated_by VARCHAR(128) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT iac_settings_budget_ck CHECK (budget_usd >= 0 AND change_threshold_usd >= 0),
    CONSTRAINT iac_settings_version_ck CHECK (version >= 1),
    CONSTRAINT iac_tenant_settings_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_tenant_settings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.savings (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    resource_id VARCHAR(128) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'OPEN',
    doc JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_savings_status_ck CHECK (status IN ('OPEN', 'ACCEPTED')),
    CONSTRAINT iac_savings_public_id_ck CHECK (public_id = id),
    CONSTRAINT iac_savings_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_savings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.drift_findings (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    stack_key VARCHAR(512) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'OPEN',
    doc JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_drift_status_ck CHECK (status IN ('OPEN', 'RESOLVED')),
    CONSTRAINT iac_drift_public_id_ck CHECK (public_id = id),
    CONSTRAINT iac_drift_findings_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_drift_findings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.state_versions (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    run_id VARCHAR(128) NOT NULL,
    stack_key VARCHAR(512) NOT NULL,
    state_hash VARCHAR(128) NOT NULL,
    lineage VARCHAR(256) NOT NULL,
    serial BIGINT NOT NULL,
    resource_count INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT iac_state_versions_count_ck CHECK (resource_count >= 0),
    CONSTRAINT iac_state_versions_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_state_versions_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE TABLE IF NOT EXISTS infrastructure_as_code.outbox (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(512) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    CONSTRAINT iac_outbox_type_ck CHECK (event_type <> ''),
    CONSTRAINT iac_outbox_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT iac_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id))
);

CREATE UNIQUE INDEX IF NOT EXISTS iac_runs_idem_uq ON infrastructure_as_code.runs (tenant_id, idempotency_key) WHERE idempotency_key <> '';
CREATE INDEX IF NOT EXISTS iac_runs_active_idx ON infrastructure_as_code.runs (status, created_at) WHERE status NOT IN ('SUCCEEDED','PARTIAL','FAILED','BLOCKED','CANCELLED');
CREATE INDEX IF NOT EXISTS iac_runs_tenant_created_idx ON infrastructure_as_code.runs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS iac_resources_tenant_idx ON infrastructure_as_code.resources (tenant_id, env, cloud);
CREATE INDEX IF NOT EXISTS iac_resources_expiry_idx ON infrastructure_as_code.resources (expires_at) WHERE status = 'ACTIVE' AND expires_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS iac_outbox_unpublished_idx ON infrastructure_as_code.outbox (occurred_at) WHERE published_at IS NULL;

CREATE OR REPLACE FUNCTION infrastructure_as_code.forbid_immutable_columns()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'id and tenant_id are immutable';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_iac_runs_immutable ON infrastructure_as_code.runs;
CREATE TRIGGER trg_iac_runs_immutable BEFORE UPDATE ON infrastructure_as_code.runs
    FOR EACH ROW EXECUTE FUNCTION infrastructure_as_code.forbid_immutable_columns();

DROP TRIGGER IF EXISTS trg_iac_stacks_immutable ON infrastructure_as_code.stacks;
CREATE TRIGGER trg_iac_stacks_immutable BEFORE UPDATE ON infrastructure_as_code.stacks
    FOR EACH ROW EXECUTE FUNCTION infrastructure_as_code.forbid_immutable_columns();

DROP TRIGGER IF EXISTS trg_iac_resources_immutable ON infrastructure_as_code.resources;
CREATE TRIGGER trg_iac_resources_immutable BEFORE UPDATE ON infrastructure_as_code.resources
    FOR EACH ROW EXECUTE FUNCTION infrastructure_as_code.forbid_immutable_columns();

DROP TRIGGER IF EXISTS trg_iac_tenant_settings_immutable ON infrastructure_as_code.tenant_settings;
CREATE TRIGGER trg_iac_tenant_settings_immutable BEFORE UPDATE ON infrastructure_as_code.tenant_settings
    FOR EACH ROW EXECUTE FUNCTION infrastructure_as_code.forbid_immutable_columns();

DROP TRIGGER IF EXISTS trg_iac_savings_immutable ON infrastructure_as_code.savings;
CREATE TRIGGER trg_iac_savings_immutable BEFORE UPDATE ON infrastructure_as_code.savings
    FOR EACH ROW EXECUTE FUNCTION infrastructure_as_code.forbid_immutable_columns();

DROP TRIGGER IF EXISTS trg_iac_drift_findings_immutable ON infrastructure_as_code.drift_findings;
CREATE TRIGGER trg_iac_drift_findings_immutable BEFORE UPDATE ON infrastructure_as_code.drift_findings
    FOR EACH ROW EXECUTE FUNCTION infrastructure_as_code.forbid_immutable_columns();

ALTER TABLE infrastructure_as_code.runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.runs FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_runs_tenant_isolation ON infrastructure_as_code.runs;
CREATE POLICY iac_runs_tenant_isolation ON infrastructure_as_code.runs
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));
DROP POLICY IF EXISTS iac_runs_platform_scope ON infrastructure_as_code.runs;
CREATE POLICY iac_runs_platform_scope ON infrastructure_as_code.runs FOR SELECT
    USING (current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE infrastructure_as_code.stacks ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.stacks FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_stacks_tenant_isolation ON infrastructure_as_code.stacks;
CREATE POLICY iac_stacks_tenant_isolation ON infrastructure_as_code.stacks
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));
DROP POLICY IF EXISTS iac_stacks_platform_scope ON infrastructure_as_code.stacks;
CREATE POLICY iac_stacks_platform_scope ON infrastructure_as_code.stacks FOR SELECT
    USING (current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE infrastructure_as_code.resources ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.resources FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_resources_tenant_isolation ON infrastructure_as_code.resources;
CREATE POLICY iac_resources_tenant_isolation ON infrastructure_as_code.resources
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));
DROP POLICY IF EXISTS iac_resources_platform_scope ON infrastructure_as_code.resources;
CREATE POLICY iac_resources_platform_scope ON infrastructure_as_code.resources FOR SELECT
    USING (current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE infrastructure_as_code.tenant_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.tenant_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_tenant_settings_tenant_isolation ON infrastructure_as_code.tenant_settings;
CREATE POLICY iac_tenant_settings_tenant_isolation ON infrastructure_as_code.tenant_settings
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE infrastructure_as_code.savings ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.savings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_savings_tenant_isolation ON infrastructure_as_code.savings;
CREATE POLICY iac_savings_tenant_isolation ON infrastructure_as_code.savings
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE infrastructure_as_code.drift_findings ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.drift_findings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_drift_findings_tenant_isolation ON infrastructure_as_code.drift_findings;
CREATE POLICY iac_drift_findings_tenant_isolation ON infrastructure_as_code.drift_findings
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE infrastructure_as_code.state_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.state_versions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_state_versions_tenant_isolation ON infrastructure_as_code.state_versions;
CREATE POLICY iac_state_versions_tenant_isolation ON infrastructure_as_code.state_versions
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE infrastructure_as_code.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE infrastructure_as_code.outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS iac_outbox_tenant_isolation ON infrastructure_as_code.outbox;
CREATE POLICY iac_outbox_tenant_isolation ON infrastructure_as_code.outbox
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));
DROP POLICY IF EXISTS iac_outbox_platform_scope ON infrastructure_as_code.outbox;
CREATE POLICY iac_outbox_platform_scope ON infrastructure_as_code.outbox FOR ALL
    USING (current_setting('app.statement_scope', true) = 'platform');

GRANT USAGE ON SCHEMA infrastructure_as_code TO svc_infrastructure_as_code;
GRANT SELECT, INSERT, UPDATE ON infrastructure_as_code.runs, infrastructure_as_code.stacks, infrastructure_as_code.resources, infrastructure_as_code.tenant_settings, infrastructure_as_code.savings, infrastructure_as_code.drift_findings, infrastructure_as_code.outbox TO svc_infrastructure_as_code;
GRANT SELECT, INSERT ON infrastructure_as_code.state_versions TO svc_infrastructure_as_code;
