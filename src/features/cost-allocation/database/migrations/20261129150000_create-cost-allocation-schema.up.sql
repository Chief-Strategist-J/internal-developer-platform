-- migration:      20261129150000
-- description:    create cost_allocation schema: allocation runs, statement lines, statement transition table
-- author:         platform-core
-- date:           2026-11-29T15:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         durable, replayable allocation runs and append-only statement lines (CA-01, CA-02, CF-04)
-- entity:         cost_allocation
-- contract_rev:   1.2
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | CHECK | TRIGGER | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS cost_allocation;
GRANT USAGE ON SCHEMA cost_allocation TO svc_cost_allocation;

CREATE TABLE IF NOT EXISTS cost_allocation.statement_state (
    code VARCHAR(16) PRIMARY KEY,
    CONSTRAINT statement_state_code_ck CHECK (code ~ '^[A-Z]{3,16}$')
);

INSERT INTO cost_allocation.statement_state (code) VALUES
    ('DRAFT'), ('RECONCILED'), ('PROVISIONAL'), ('BLOCKED'), ('PUBLISHED')
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS cost_allocation.statement_transition (
    from_state VARCHAR(16) NOT NULL,
    to_state VARCHAR(16) NOT NULL,
    CONSTRAINT statement_transition_pk PRIMARY KEY (from_state, to_state),
    CONSTRAINT statement_transition_from_fk FOREIGN KEY (from_state) REFERENCES cost_allocation.statement_state (code) ON DELETE RESTRICT,
    CONSTRAINT statement_transition_to_fk FOREIGN KEY (to_state) REFERENCES cost_allocation.statement_state (code) ON DELETE RESTRICT,
    CONSTRAINT statement_transition_self_ck CHECK (from_state <> to_state)
);

INSERT INTO cost_allocation.statement_transition (from_state, to_state) VALUES
    ('DRAFT', 'RECONCILED'), ('DRAFT', 'PROVISIONAL'), ('DRAFT', 'BLOCKED'),
    ('PROVISIONAL', 'RECONCILED'), ('PROVISIONAL', 'BLOCKED'),
    ('BLOCKED', 'DRAFT'), ('RECONCILED', 'PUBLISHED')
ON CONFLICT (from_state, to_state) DO NOTHING;

CREATE TABLE IF NOT EXISTS cost_allocation.allocation_runs (
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(40) NOT NULL DEFAULT ('carun_' || substr(md5(random()::text || clock_timestamp()::text), 1, 26)),
    invoice_month CHAR(7) NOT NULL,
    currency CHAR(3) NOT NULL,
    source VARCHAR(16) NOT NULL,
    state VARCHAR(16) NOT NULL,
    rule_version VARCHAR(64) NOT NULL,
    inputs_hash CHAR(64) NOT NULL,
    result_hash CHAR(64) NOT NULL,
    allocated_minor BIGINT NOT NULL,
    invoice_minor BIGINT NOT NULL,
    difference_minor BIGINT NOT NULL,
    input_snapshot JSONB NOT NULL,
    result JSONB NOT NULL,
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT allocation_runs_pk PRIMARY KEY (id),
    CONSTRAINT allocation_runs_public_id_uk UNIQUE (public_id),
    CONSTRAINT allocation_runs_id_canon_ck CHECK (id ~ '^[A-Za-z0-9._-]{1,128}$'),
    CONSTRAINT allocation_runs_public_id_fmt_ck CHECK (public_id ~ '^carun_[0-9a-f]{26}$'),
    CONSTRAINT allocation_runs_month_ck CHECK (invoice_month ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT allocation_runs_currency_ck CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT allocation_runs_source_ck CHECK (source IN ('EXPORT', 'ESTIMATE')),
    CONSTRAINT allocation_runs_state_fk FOREIGN KEY (state) REFERENCES cost_allocation.statement_state (code) ON DELETE RESTRICT,
    CONSTRAINT allocation_runs_rule_version_ck CHECK (rule_version = btrim(rule_version)),
    CONSTRAINT allocation_runs_inputs_hash_ck CHECK (inputs_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT allocation_runs_result_hash_ck CHECK (result_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT allocation_runs_difference_ck CHECK (difference_minor = invoice_minor - allocated_minor),
    CONSTRAINT allocation_runs_snapshot_json_ck CHECK (jsonb_typeof(input_snapshot) = 'object'),
    CONSTRAINT allocation_runs_result_json_ck CHECK (jsonb_typeof(result) = 'object'),
    CONSTRAINT allocation_runs_version_pos_ck CHECK (version >= 1),
    CONSTRAINT allocation_runs_published_reconciled_ck CHECK (state <> 'PUBLISHED' OR difference_minor = 0)
);

CREATE INDEX IF NOT EXISTS allocation_runs_month_state_ix ON cost_allocation.allocation_runs (invoice_month, state);

CREATE TABLE IF NOT EXISTS cost_allocation.statement_lines (
    run_id VARCHAR(128) NOT NULL,
    line_no INTEGER NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    service_id VARCHAR(128) NOT NULL DEFAULT '',
    cost_center VARCHAR(128) NOT NULL,
    invoice_month CHAR(7) NOT NULL,
    usage_month CHAR(7) NOT NULL,
    cost_type VARCHAR(32) NOT NULL,
    net_minor BIGINT NOT NULL,
    currency CHAR(3) NOT NULL,
    source_line_ids JSONB NOT NULL,
    CONSTRAINT statement_lines_pk PRIMARY KEY (run_id, line_no),
    CONSTRAINT statement_lines_run_fk FOREIGN KEY (run_id) REFERENCES cost_allocation.allocation_runs (id) ON DELETE RESTRICT,
    CONSTRAINT statement_lines_kind_ck CHECK (kind IN ('TENANT', 'PLATFORM', 'IDLE', 'UNLABELLED')),
    CONSTRAINT statement_lines_tenant_ck CHECK (tenant_id = btrim(tenant_id)),
    CONSTRAINT statement_lines_cost_center_ck CHECK (cost_center <> '' AND cost_center = btrim(cost_center)),
    CONSTRAINT statement_lines_months_ck CHECK (invoice_month ~ '^\d{4}-(0[1-9]|1[0-2])$' AND usage_month ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT statement_lines_currency_ck CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT statement_lines_sources_json_ck CHECK (jsonb_typeof(source_line_ids) = 'array')
);

CREATE INDEX IF NOT EXISTS statement_lines_tenant_month_ix ON cost_allocation.statement_lines (tenant_id, invoice_month);

CREATE OR REPLACE FUNCTION cost_allocation.allocation_runs_before_write() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, cost_allocation AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.created_at := now();
        NEW.updated_at := NEW.created_at;
        NEW.version := 1;
        RETURN NEW;
    END IF;
    IF NEW.id IS DISTINCT FROM OLD.id OR NEW.public_id IS DISTINCT FROM OLD.public_id
       OR NEW.correlation_id IS DISTINCT FROM OLD.correlation_id OR NEW.created_at IS DISTINCT FROM OLD.created_at
       OR NEW.invoice_month IS DISTINCT FROM OLD.invoice_month OR NEW.inputs_hash IS DISTINCT FROM OLD.inputs_hash
       OR NEW.result_hash IS DISTINCT FROM OLD.result_hash OR NEW.input_snapshot IS DISTINCT FROM OLD.input_snapshot
       OR NEW.allocated_minor IS DISTINCT FROM OLD.allocated_minor OR NEW.invoice_minor IS DISTINCT FROM OLD.invoice_minor
       OR NEW.rule_version IS DISTINCT FROM OLD.rule_version OR NEW.source IS DISTINCT FROM OLD.source THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'allocation_runs_immutable_tg', MESSAGE = 'allocation run inputs and results are immutable';
    END IF;
    IF NEW.state IS DISTINCT FROM OLD.state AND NOT EXISTS (
        SELECT 1 FROM cost_allocation.statement_transition t WHERE t.from_state = OLD.state AND t.to_state = NEW.state) THEN
        RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'allocation_runs_transition_tg',
            MESSAGE = format('illegal statement transition %s -> %s', OLD.state, NEW.state);
    END IF;
    NEW.updated_at := now();
    NEW.version := OLD.version + 1;
    RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS allocation_runs_before_write ON cost_allocation.allocation_runs;
CREATE TRIGGER allocation_runs_before_write BEFORE INSERT OR UPDATE ON cost_allocation.allocation_runs
    FOR EACH ROW EXECUTE FUNCTION cost_allocation.allocation_runs_before_write();

CREATE OR REPLACE FUNCTION cost_allocation.statement_lines_append_only() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    RAISE EXCEPTION USING ERRCODE = '23514', CONSTRAINT = 'statement_lines_append_only_tg', MESSAGE = 'statement lines are append-only';
END $$;

DROP TRIGGER IF EXISTS statement_lines_append_only ON cost_allocation.statement_lines;
CREATE TRIGGER statement_lines_append_only BEFORE UPDATE OR DELETE ON cost_allocation.statement_lines
    FOR EACH ROW EXECUTE FUNCTION cost_allocation.statement_lines_append_only();

ALTER TABLE cost_allocation.statement_lines ENABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS statement_lines_tenant_isolation ON cost_allocation.statement_lines;
CREATE POLICY statement_lines_tenant_isolation ON cost_allocation.statement_lines
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (current_setting('app.statement_scope', true) = 'platform');

GRANT SELECT, INSERT ON cost_allocation.statement_lines TO svc_cost_allocation;
GRANT SELECT, INSERT, UPDATE ON cost_allocation.allocation_runs TO svc_cost_allocation;
GRANT SELECT ON cost_allocation.statement_state, cost_allocation.statement_transition TO svc_cost_allocation;
