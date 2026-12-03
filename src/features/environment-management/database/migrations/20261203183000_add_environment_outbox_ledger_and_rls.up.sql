-- migration:      20261203183000
-- description:    add environment_management operation_ledger, outbox, processed_events, extended columns, and RLS
-- author:         platform-core
-- date:           2026-12-03T18:30:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         G-09 atomic outbox, idempotent operation ledger, and full tenant RLS across environment_management
-- entity:         environment_management
-- contract_rev:   3.0
-- lock_timeout:   3s
-- recipe:         ALTER | TABLE | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

ALTER TABLE environment_management.env_classes
    ADD COLUMN IF NOT EXISTS max_quota_per_tenant INTEGER NOT NULL DEFAULT 20;

ALTER TABLE environment_management.env_types
    ADD COLUMN IF NOT EXISTS required_apis JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS allow_emergency BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE environment_management.environments
    ADD COLUMN IF NOT EXISTS project_numbers JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS data_classes JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS posture_status VARCHAR(64) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS retention_decision VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS terraform_stack VARCHAR(128) NOT NULL DEFAULT '';

ALTER TABLE environment_management.ephemeral_previews
    ADD COLUMN IF NOT EXISTS namespace VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS dns_record VARCHAR(256) NOT NULL DEFAULT '';

ALTER TABLE environment_management.cross_env_flows
    ADD COLUMN IF NOT EXISTS tenant_ref VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rendered_controls JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE environment_management.promotions
    ADD COLUMN IF NOT EXISTS tenant_ref VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS app_ref VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS emergency BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS incident_link VARCHAR(256) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS break_glass_approvers JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS pr_url VARCHAR(512) NOT NULL DEFAULT '';

ALTER TABLE environment_management.access_requests
    ADD COLUMN IF NOT EXISTS tenant_ref VARCHAR(128) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ticket_ref VARCHAR(128) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS environment_management.operation_ledger (
    id VARCHAR(128) NOT NULL,
    env_uid VARCHAR(128) NOT NULL DEFAULT '',
    tenant_ref VARCHAR(128) NOT NULL DEFAULT '',
    idempotency_key VARCHAR(256) NOT NULL,
    operation_type VARCHAR(64) NOT NULL,
    external_op_name VARCHAR(256) NOT NULL DEFAULT '',
    step VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL,
    error_message TEXT NOT NULL DEFAULT '',
    request_id VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_op_ledger_pk PRIMARY KEY (id),
    CONSTRAINT em_op_ledger_idemp_uq UNIQUE (idempotency_key)
);

CREATE TABLE IF NOT EXISTS environment_management.outbox (
    id VARCHAR(128) NOT NULL,
    tenant_ref VARCHAR(128) NOT NULL DEFAULT '',
    aggregate_type VARCHAR(64) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    aggregate_version BIGINT NOT NULL DEFAULT 1,
    event_type VARCHAR(128) NOT NULL,
    schema_version VARCHAR(16) NOT NULL DEFAULT 'v1',
    payload TEXT NOT NULL,
    headers JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    CONSTRAINT em_outbox_pk PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS idx_em_outbox_unpublished
    ON environment_management.outbox (occurred_at)
    WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS environment_management.processed_events (
    event_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT em_processed_events_pk PRIMARY KEY (event_id)
);

ALTER TABLE environment_management.cross_env_flows ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.promotions ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.access_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.operation_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_management.outbox ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS em_flows_tenant_isolation ON environment_management.cross_env_flows;
CREATE POLICY em_flows_tenant_isolation ON environment_management.cross_env_flows
    USING (tenant_ref = current_setting('app.current_tenant', true) OR current_setting('app.current_tenant', true) = '');

DROP POLICY IF EXISTS em_promotions_tenant_isolation ON environment_management.promotions;
CREATE POLICY em_promotions_tenant_isolation ON environment_management.promotions
    USING (tenant_ref = current_setting('app.current_tenant', true) OR current_setting('app.current_tenant', true) = '');

DROP POLICY IF EXISTS em_access_tenant_isolation ON environment_management.access_requests;
CREATE POLICY em_access_tenant_isolation ON environment_management.access_requests
    USING (tenant_ref = current_setting('app.current_tenant', true) OR current_setting('app.current_tenant', true) = '');

DROP POLICY IF EXISTS em_op_ledger_tenant_isolation ON environment_management.operation_ledger;
CREATE POLICY em_op_ledger_tenant_isolation ON environment_management.operation_ledger
    USING (tenant_ref = current_setting('app.current_tenant', true) OR current_setting('app.current_tenant', true) = '');

DROP POLICY IF EXISTS em_outbox_tenant_isolation ON environment_management.outbox;
CREATE POLICY em_outbox_tenant_isolation ON environment_management.outbox
    USING (tenant_ref = current_setting('app.current_tenant', true) OR current_setting('app.current_tenant', true) = '');

REVOKE ALL ON SCHEMA environment_management FROM PUBLIC;
GRANT USAGE ON SCHEMA environment_management TO svc_environment_management;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA environment_management TO svc_environment_management;
GRANT SELECT, UPDATE ON environment_management.outbox TO svc_outbox_relay;
