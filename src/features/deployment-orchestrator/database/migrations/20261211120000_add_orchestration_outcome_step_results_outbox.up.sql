-- migration:      20261211120000
-- description:    add step_results, process_outcome, and outbox tables for Temporal durable orchestration (H-50, H-53)
-- author:         platform-core
-- date:           2026-12-11T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE IF NOT EXISTS for new tables only; no rewrite of deployment_runs)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (additive tables; existing readers unaffected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | FK_NOT_VALID | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS deployment_orchestrator.step_results (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    step_key VARCHAR(255) NOT NULL,
    step_contract VARCHAR(128) NOT NULL,
    outcome_class VARCHAR(32) NOT NULL DEFAULT '',
    succeeded BOOLEAN NOT NULL,
    output_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    fencing_token BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '30 days'),
    CONSTRAINT do_step_results_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_step_results_key_uq UNIQUE (tenant_id, step_key),
    CONSTRAINT do_step_results_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT do_step_results_key_ck CHECK (step_key <> '' AND step_key = btrim(step_key)),
    CONSTRAINT do_step_results_contract_ck CHECK (step_contract <> '' AND step_contract = btrim(step_contract)),
    CONSTRAINT do_step_results_token_ck CHECK (fencing_token >= 0)
);

CREATE INDEX IF NOT EXISTS idx_do_step_results_expires
    ON deployment_orchestrator.step_results (expires_at);

CREATE TABLE IF NOT EXISTS deployment_orchestrator.process_outcome (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    process_id VARCHAR(128) NOT NULL,
    instance_id VARCHAR(128) NOT NULL,
    run_id VARCHAR(128) NOT NULL,
    outcome VARCHAR(32) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    endpoint_url TEXT NOT NULL DEFAULT '',
    stages_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT do_process_outcome_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_process_outcome_instance_uq UNIQUE (tenant_id, process_id, instance_id),
    CONSTRAINT do_process_outcome_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT do_process_outcome_outcome_ck CHECK (outcome IN ('completed', 'rejected', 'compensated', 'failed', 'cancelled'))
);

ALTER TABLE deployment_orchestrator.process_outcome
    DROP CONSTRAINT IF EXISTS do_process_outcome_run_fk;
ALTER TABLE deployment_orchestrator.process_outcome
    ADD CONSTRAINT do_process_outcome_run_fk FOREIGN KEY (tenant_id, run_id)
    REFERENCES deployment_orchestrator.deployment_runs (tenant_id, id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE deployment_orchestrator.process_outcome
    VALIDATE CONSTRAINT do_process_outcome_run_fk;

CREATE TABLE IF NOT EXISTS deployment_orchestrator.outbox (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    schema_version VARCHAR(32) NOT NULL DEFAULT 'v1',
    visibility VARCHAR(32) NOT NULL DEFAULT 'internal',
    payload JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    CONSTRAINT do_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT do_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT do_outbox_agg_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT do_outbox_type_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT do_outbox_vis_ck CHECK (visibility IN ('internal', 'integration'))
);

CREATE INDEX IF NOT EXISTS idx_do_outbox_unpublished
    ON deployment_orchestrator.outbox (occurred_at, id)
    WHERE published_at IS NULL;

ALTER TABLE deployment_orchestrator.step_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.step_results FORCE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.process_outcome ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.process_outcome FORCE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployment_orchestrator.outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS do_step_results_tenant_isolation ON deployment_orchestrator.step_results;
CREATE POLICY do_step_results_tenant_isolation ON deployment_orchestrator.step_results
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS do_process_outcome_tenant_isolation ON deployment_orchestrator.process_outcome;
CREATE POLICY do_process_outcome_tenant_isolation ON deployment_orchestrator.process_outcome
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));

DROP POLICY IF EXISTS do_outbox_tenant_isolation ON deployment_orchestrator.outbox;
CREATE POLICY do_outbox_tenant_isolation ON deployment_orchestrator.outbox
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_deployment_orchestrator') THEN
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.step_results TO svc_deployment_orchestrator;
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.process_outcome TO svc_deployment_orchestrator;
        GRANT SELECT, INSERT, UPDATE ON deployment_orchestrator.outbox TO svc_deployment_orchestrator;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_outbox_relay') THEN
        GRANT USAGE ON SCHEMA deployment_orchestrator TO svc_outbox_relay;
        GRANT SELECT, UPDATE ON deployment_orchestrator.outbox TO svc_outbox_relay;
    END IF;
END $$;
