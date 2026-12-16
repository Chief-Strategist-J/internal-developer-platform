-- migration:      20261210120000
-- description:    create slo_management schema, tenant_ref projection, RLS policies, triggers, and all 9 tables per DC-17..DC-74
-- author:         platform-core
-- date:           2026-12-10T12:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE SCHEMA, ROLE, FUNCTION, TRIGGER, and TABLE (new relations only; zero contention on existing tables)
-- replica_impact: negligible (empty schema and tables DDL only)
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         durable PostgreSQL backing for SLO definitions, immutable evaluation ledger, alert dispatches, error budget freezes, VP overrides, immutable monthly scorecards, outbox, and processed events
-- entity:         slo_management.*
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         ROLE | SCHEMA | PROJECTION | TABLE | CHECK | RESTRICT FK | FORCE RLS | TRIGGER | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'svc_slo_management') THEN
        CREATE ROLE svc_slo_management NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'idp_app') THEN
        GRANT svc_slo_management TO idp_app;
    END IF;
END
$$;

CREATE SCHEMA IF NOT EXISTS slo_management;

REVOKE ALL ON SCHEMA slo_management FROM PUBLIC;
GRANT USAGE ON SCHEMA slo_management TO svc_slo_management;

CREATE TABLE IF NOT EXISTS slo_management.tenant_ref (
    tenant_id VARCHAR(128) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_tenant_ref_pk PRIMARY KEY (tenant_id),
    CONSTRAINT slo_tenant_ref_id_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT slo_tenant_ref_status_ck CHECK (status IN ('ACTIVE', 'SUSPENDED', 'OFFBOARDED'))
);

COMMENT ON TABLE slo_management.tenant_ref IS 'Local tenant status projection enforcing active-tenant referential integrity (DC-71).';
COMMENT ON COLUMN slo_management.tenant_ref.tenant_id IS 'Tenant identifier synchronized from identity/tenancy authority.';

CREATE TABLE IF NOT EXISTS slo_management.slo_definitions (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    namespace VARCHAR(63) NOT NULL,
    owner_group VARCHAR(128) NOT NULL,
    name VARCHAR(128) NOT NULL,
    sli_kind VARCHAR(32) NOT NULL,
    target_ppm BIGINT NOT NULL,
    window_days INT NOT NULL,
    good_events_query TEXT NOT NULL,
    total_events_query TEXT NOT NULL,
    latency_threshold_ms INT NOT NULL DEFAULT 0,
    min_traffic_floor BIGINT NOT NULL,
    min_absolute_error_count BIGINT NOT NULL,
    freeze_mode VARCHAR(32) NOT NULL,
    crd_family VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'DRAFT',
    spec_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_defs_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_defs_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_defs_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT slo_defs_service_name_uk UNIQUE (tenant_id, service_name, name),
    CONSTRAINT slo_defs_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_defs_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT slo_defs_dns_ck CHECK (service_name ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    CONSTRAINT slo_defs_ns_ck CHECK (namespace <> '' AND namespace = btrim(namespace)),
    CONSTRAINT slo_defs_owner_ck CHECK (owner_group <> '' AND owner_group = btrim(owner_group)),
    CONSTRAINT slo_defs_name_ck CHECK (name <> '' AND name = btrim(name)),
    CONSTRAINT slo_defs_kind_ck CHECK (sli_kind IN ('AVAILABILITY', 'LATENCY')),
    CONSTRAINT slo_defs_target_ppm_ck CHECK (target_ppm > 0 AND target_ppm < 1000000),
    CONSTRAINT slo_defs_window_days_ck CHECK (window_days >= 1 AND window_days <= 90),
    CONSTRAINT slo_defs_queries_ck CHECK (good_events_query <> '' AND total_events_query <> ''),
    CONSTRAINT slo_defs_latency_ms_ck CHECK (latency_threshold_ms >= 0),
    CONSTRAINT slo_defs_min_traffic_ck CHECK (min_traffic_floor > 0),
    CONSTRAINT slo_defs_min_errors_ck CHECK (min_absolute_error_count > 0),
    CONSTRAINT slo_defs_freeze_mode_ck CHECK (freeze_mode IN ('ENFORCE', 'AUDIT_ONLY')),
    CONSTRAINT slo_defs_crd_family_ck CHECK (crd_family IN ('SLOTH', 'PYRRA')),
    CONSTRAINT slo_defs_status_ck CHECK (status IN ('DRAFT', 'ACTIVE', 'FROZEN', 'RETIRED')),
    CONSTRAINT slo_defs_spec_json_ck CHECK (jsonb_typeof(spec_json) = 'object')
);

COMMENT ON TABLE slo_management.slo_definitions IS 'Declarative tenant-scoped SLO definitions using fixed-point ppm targets.';
COMMENT ON COLUMN slo_management.slo_definitions.target_ppm IS 'Target availability/latency SLO in parts-per-million (e.g. 999000 = 99.9%).';

CREATE TABLE IF NOT EXISTS slo_management.slo_evaluations (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    slo_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    total_requests BIGINT NOT NULL,
    consumed_errors BIGINT NOT NULL,
    allowable_errors BIGINT NOT NULL,
    sli_ppm BIGINT NOT NULL,
    remaining_budget_ppm BIGINT NOT NULL,
    long_1h_burn_milli BIGINT NOT NULL DEFAULT 0,
    short_5m_burn_milli BIGINT NOT NULL DEFAULT 0,
    long_6h_burn_milli BIGINT NOT NULL DEFAULT 0,
    short_30m_burn_milli BIGINT NOT NULL DEFAULT 0,
    slow_long_burn_milli BIGINT NOT NULL DEFAULT 0,
    slow_short_burn_milli BIGINT NOT NULL DEFAULT 0,
    low_volume_deferred BOOLEAN NOT NULL DEFAULT FALSE,
    budget_state VARCHAR(32) NOT NULL,
    burn_classification VARCHAR(32) NOT NULL,
    evaluated_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_evals_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_evals_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_evals_slo_fk FOREIGN KEY (tenant_id, slo_id) REFERENCES slo_management.slo_definitions(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT slo_evals_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT slo_evals_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_evals_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT slo_evals_svc_ck CHECK (service_name <> '' AND service_name = btrim(service_name)),
    CONSTRAINT slo_evals_counts_ck CHECK (total_requests >= 0 AND consumed_errors >= 0 AND allowable_errors >= 0),
    CONSTRAINT slo_evals_sli_ppm_ck CHECK (sli_ppm >= 0 AND sli_ppm <= 1000000),
    CONSTRAINT slo_evals_budget_state_ck CHECK (budget_state IN ('BUDGET_CALCULATED', 'DEFERRED_LOW_TRAFFIC', 'ERROR_BUDGET_DEPLETED')),
    CONSTRAINT slo_evals_burn_class_ck CHECK (burn_classification IN ('OK', 'CRITICAL_BURN', 'SEVERE_BURN', 'SLOW_BURN', 'SUPPRESSED_LOW_TRAFFIC'))
);

COMMENT ON TABLE slo_management.slo_evaluations IS 'Immutable append-only SLI and error-budget evaluation ledger.';
COMMENT ON COLUMN slo_management.slo_evaluations.remaining_budget_ppm IS 'Remaining error budget in ppm (1000000 = 100%, <= 0 = exhausted).';

CREATE TABLE IF NOT EXISTS slo_management.slo_alert_dispatches (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    slo_id VARCHAR(128) NOT NULL,
    evaluation_id VARCHAR(128) NOT NULL,
    idempotency_key VARCHAR(255) NOT NULL,
    channel VARCHAR(32) NOT NULL,
    severity VARCHAR(32) NOT NULL,
    burn_rate_milli BIGINT NOT NULL,
    sla_minutes INT NOT NULL DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'PENDING',
    external_ref VARCHAR(255) NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_dispatches_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_dispatches_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_dispatches_slo_fk FOREIGN KEY (tenant_id, slo_id) REFERENCES slo_management.slo_definitions(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT slo_dispatches_eval_fk FOREIGN KEY (tenant_id, evaluation_id) REFERENCES slo_management.slo_evaluations(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT slo_dispatches_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT slo_dispatches_idemp_uk UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT slo_dispatches_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_dispatches_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT slo_dispatches_idemp_ck CHECK (idempotency_key <> '' AND idempotency_key = btrim(idempotency_key)),
    CONSTRAINT slo_dispatches_channel_ck CHECK (channel IN ('PAGERDUTY', 'JIRA')),
    CONSTRAINT slo_dispatches_severity_ck CHECK (severity IN ('CRITICAL_BURN', 'SEVERE_BURN', 'SLOW_BURN')),
    CONSTRAINT slo_dispatches_burn_ck CHECK (burn_rate_milli > 0),
    CONSTRAINT slo_dispatches_sla_ck CHECK (sla_minutes >= 0),
    CONSTRAINT slo_dispatches_status_ck CHECK (status IN ('PENDING', 'DISPATCHED', 'PENDING_CONFIRMATION', 'FAILED_TERMINAL', 'RESOLVED'))
);

COMMENT ON TABLE slo_management.slo_alert_dispatches IS 'Idempotent PagerDuty and Jira alert dispatch ledger with PENDING_CONFIRMATION ambiguity state (I-43).';

CREATE TABLE IF NOT EXISTS slo_management.error_budget_freezes (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    slo_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    freeze_mode VARCHAR(32) NOT NULL,
    remaining_budget_ppm BIGINT NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    reason TEXT NOT NULL DEFAULT '',
    activated_at TIMESTAMPTZ NOT NULL,
    recovered_at TIMESTAMPTZ NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_freezes_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_freezes_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_freezes_slo_fk FOREIGN KEY (tenant_id, slo_id) REFERENCES slo_management.slo_definitions(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT slo_freezes_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT slo_freezes_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_freezes_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT slo_freezes_svc_ck CHECK (service_name <> '' AND service_name = btrim(service_name)),
    CONSTRAINT slo_freezes_mode_ck CHECK (freeze_mode IN ('ENFORCE', 'AUDIT_ONLY')),
    CONSTRAINT slo_freezes_status_ck CHECK (status IN ('ACTIVE', 'RECOVERED'))
);

COMMENT ON TABLE slo_management.error_budget_freezes IS 'Active and historical error-budget exhaustion feature freeze records (P1-02).';

CREATE TABLE IF NOT EXISTS slo_management.budget_overrides (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    slo_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(63) NOT NULL,
    override_token_hash CHAR(64) NOT NULL,
    approved_by VARCHAR(128) NOT NULL,
    approver_role VARCHAR(64) NOT NULL,
    justification TEXT NOT NULL,
    deployment_id VARCHAR(128) NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_overrides_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_overrides_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_overrides_slo_fk FOREIGN KEY (tenant_id, slo_id) REFERENCES slo_management.slo_definitions(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT slo_overrides_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT slo_overrides_hash_uk UNIQUE (tenant_id, override_token_hash),
    CONSTRAINT slo_overrides_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_overrides_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT slo_overrides_svc_ck CHECK (service_name <> '' AND service_name = btrim(service_name)),
    CONSTRAINT slo_overrides_hash_ck CHECK (override_token_hash ~ '^[a-f0-9]{64}$'),
    CONSTRAINT slo_overrides_approver_ck CHECK (approved_by <> '' AND approved_by = btrim(approved_by)),
    CONSTRAINT slo_overrides_role_ck CHECK (approver_role IN ('VP_ENGINEERING', 'DIRECTOR')),
    CONSTRAINT slo_overrides_just_ck CHECK (justification <> '' AND justification = btrim(justification)),
    CONSTRAINT slo_overrides_status_ck CHECK (status IN ('ACTIVE', 'CONSUMED', 'EXPIRED', 'REVOKED'))
);

COMMENT ON TABLE slo_management.budget_overrides IS 'VP/Director single-use emergency override tokens stored strictly as lowercase SHA-256 hex digests (DC-47, DC-130).';

CREATE TABLE IF NOT EXISTS slo_management.slo_monthly_scorecards (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    period_month VARCHAR(7) NOT NULL,
    service_count INT NOT NULL,
    met_count INT NOT NULL,
    breached_count INT NOT NULL,
    entries_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    generated_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_scorecards_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_scorecards_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_scorecards_public_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT slo_scorecards_period_uk UNIQUE (tenant_id, period_month),
    CONSTRAINT slo_scorecards_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_scorecards_pub_ck CHECK (public_id <> '' AND public_id = btrim(public_id)),
    CONSTRAINT slo_scorecards_period_ck CHECK (period_month ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT slo_scorecards_counts_ck CHECK (service_count >= 0 AND met_count >= 0 AND breached_count >= 0 AND met_count + breached_count = service_count),
    CONSTRAINT slo_scorecards_entries_json_ck CHECK (jsonb_typeof(entries_json) = 'array')
);

COMMENT ON TABLE slo_management.slo_monthly_scorecards IS 'Immutable append-only monthly executive reliability compliance scorecards across tenant microservices.';

CREATE TABLE IF NOT EXISTS slo_management.slo_outbox_events (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    aggregate_type VARCHAR(128) NOT NULL,
    aggregate_id VARCHAR(128) NOT NULL,
    aggregate_version BIGINT NOT NULL DEFAULT 1,
    event_type VARCHAR(255) NOT NULL,
    schema_version VARCHAR(32) NOT NULL DEFAULT 'v1',
    payload_json JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ NULL,
    CONSTRAINT slo_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_outbox_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_outbox_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_outbox_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT slo_outbox_agg_ck CHECK (aggregate_id <> '' AND aggregate_id = btrim(aggregate_id)),
    CONSTRAINT slo_outbox_evt_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT slo_outbox_payload_json_ck CHECK (jsonb_typeof(payload_json) = 'object')
);

COMMENT ON TABLE slo_management.slo_outbox_events IS 'Append-only transactional outbox ledger for slo-management domain events.';

CREATE TABLE IF NOT EXISTS slo_management.processed_events (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    event_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(255) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT slo_processed_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT slo_processed_tenant_fk FOREIGN KEY (tenant_id) REFERENCES slo_management.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT slo_processed_event_uk UNIQUE (tenant_id, event_id),
    CONSTRAINT slo_processed_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT slo_processed_evtid_ck CHECK (event_id <> '' AND event_id = btrim(event_id)),
    CONSTRAINT slo_processed_evttype_ck CHECK (event_type <> '' AND event_type = btrim(event_type))
);

COMMENT ON TABLE slo_management.processed_events IS 'Idempotent consumer deduplication ledger for inbound domain events.';

CREATE INDEX IF NOT EXISTS idx_slo_defs_status ON slo_management.slo_definitions (tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_slo_defs_service ON slo_management.slo_definitions (tenant_id, service_name);
CREATE INDEX IF NOT EXISTS idx_slo_evals_slo_fk ON slo_management.slo_evaluations (tenant_id, slo_id, evaluated_at DESC);
CREATE INDEX IF NOT EXISTS idx_slo_dispatches_slo_fk ON slo_management.slo_alert_dispatches (tenant_id, slo_id, status);
CREATE INDEX IF NOT EXISTS idx_slo_dispatches_eval_fk ON slo_management.slo_alert_dispatches (tenant_id, evaluation_id);
CREATE INDEX IF NOT EXISTS idx_slo_freezes_slo_fk ON slo_management.error_budget_freezes (tenant_id, slo_id, status);
CREATE UNIQUE INDEX IF NOT EXISTS idx_slo_freezes_active_uk ON slo_management.error_budget_freezes (tenant_id, slo_id) WHERE status = 'ACTIVE';
CREATE INDEX IF NOT EXISTS idx_slo_overrides_slo_fk ON slo_management.budget_overrides (tenant_id, slo_id, status);
CREATE INDEX IF NOT EXISTS idx_slo_scorecards_period ON slo_management.slo_monthly_scorecards (tenant_id, period_month);
CREATE INDEX IF NOT EXISTS idx_slo_outbox_unpub ON slo_management.slo_outbox_events (occurred_at) WHERE published_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_slo_processed_event ON slo_management.processed_events (tenant_id, event_id);

CREATE OR REPLACE FUNCTION slo_management.slo_require_active_tenant()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    t_status TEXT;
BEGIN
    SELECT status INTO t_status FROM slo_management.tenant_ref WHERE tenant_id = NEW.tenant_id;
    IF t_status IS NULL OR t_status <> 'ACTIVE' THEN
        RAISE EXCEPTION 'tenant % is not ACTIVE in slo_management.tenant_ref (status=%)', NEW.tenant_id, COALESCE(t_status, 'MISSING');
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION slo_management.slo_bump_version_and_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.version IS NOT DISTINCT FROM OLD.version THEN
        NEW.version := OLD.version + 1;
    ELSIF NEW.version <> OLD.version + 1 THEN
        RAISE EXCEPTION 'optimistic version conflict: expected %, got %', OLD.version + 1, NEW.version;
    END IF;
    NEW.updated_at := NOW();
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION slo_management.slo_guard_ledger_immutable()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'table %.% is append-only; % is forbidden', TG_TABLE_SCHEMA, TG_TABLE_NAME, TG_OP;
END;
$$;

CREATE OR REPLACE FUNCTION slo_management.slo_guard_outbox_immutable()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'slo_management.slo_outbox_events is append-only; DELETE is forbidden';
    END IF;
    IF OLD.published_at IS NOT NULL THEN
        RAISE EXCEPTION 'outbox event % already published and immutable', OLD.id;
    END IF;
    IF NEW.published_at IS NULL
        OR NEW.tenant_id IS DISTINCT FROM OLD.tenant_id
        OR NEW.id IS DISTINCT FROM OLD.id
        OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
        OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
        OR NEW.aggregate_version IS DISTINCT FROM OLD.aggregate_version
        OR NEW.event_type IS DISTINCT FROM OLD.event_type
        OR NEW.schema_version IS DISTINCT FROM OLD.schema_version
        OR NEW.payload_json IS DISTINCT FROM OLD.payload_json
        OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at THEN
        RAISE EXCEPTION 'only published_at may be set once on slo_management.slo_outbox_events';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_definitions;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.slo_definitions
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_evaluations;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.slo_evaluations
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_alert_dispatches;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.slo_alert_dispatches
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.error_budget_freezes;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.error_budget_freezes
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.budget_overrides;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.budget_overrides
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_monthly_scorecards;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.slo_monthly_scorecards
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.slo_outbox_events;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.slo_outbox_events
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_require_active_tenant_tg ON slo_management.processed_events;
CREATE TRIGGER slo_require_active_tenant_tg
    BEFORE INSERT OR UPDATE ON slo_management.processed_events
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_require_active_tenant();

DROP TRIGGER IF EXISTS slo_tenant_ref_ver_tg ON slo_management.tenant_ref;
CREATE TRIGGER slo_tenant_ref_ver_tg
    BEFORE UPDATE ON slo_management.tenant_ref
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS slo_defs_ver_tg ON slo_management.slo_definitions;
CREATE TRIGGER slo_defs_ver_tg
    BEFORE UPDATE ON slo_management.slo_definitions
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS slo_dispatches_ver_tg ON slo_management.slo_alert_dispatches;
CREATE TRIGGER slo_dispatches_ver_tg
    BEFORE UPDATE ON slo_management.slo_alert_dispatches
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS slo_freezes_ver_tg ON slo_management.error_budget_freezes;
CREATE TRIGGER slo_freezes_ver_tg
    BEFORE UPDATE ON slo_management.error_budget_freezes
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS slo_overrides_ver_tg ON slo_management.budget_overrides;
CREATE TRIGGER slo_overrides_ver_tg
    BEFORE UPDATE ON slo_management.budget_overrides
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_bump_version_and_updated_at();

DROP TRIGGER IF EXISTS slo_evals_immutable_tg ON slo_management.slo_evaluations;
CREATE TRIGGER slo_evals_immutable_tg
    BEFORE UPDATE OR DELETE ON slo_management.slo_evaluations
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_guard_ledger_immutable();

DROP TRIGGER IF EXISTS slo_scorecards_immutable_tg ON slo_management.slo_monthly_scorecards;
CREATE TRIGGER slo_scorecards_immutable_tg
    BEFORE UPDATE OR DELETE ON slo_management.slo_monthly_scorecards
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_guard_ledger_immutable();

DROP TRIGGER IF EXISTS slo_processed_immutable_tg ON slo_management.processed_events;
CREATE TRIGGER slo_processed_immutable_tg
    BEFORE UPDATE OR DELETE ON slo_management.processed_events
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_guard_ledger_immutable();

DROP TRIGGER IF EXISTS slo_outbox_immutable_tg ON slo_management.slo_outbox_events;
CREATE TRIGGER slo_outbox_immutable_tg
    BEFORE UPDATE OR DELETE ON slo_management.slo_outbox_events
    FOR EACH ROW EXECUTE FUNCTION slo_management.slo_guard_outbox_immutable();

ALTER TABLE slo_management.tenant_ref ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.tenant_ref FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_tenant_ref_tenant_isolation ON slo_management.tenant_ref;
CREATE POLICY slo_tenant_ref_tenant_isolation ON slo_management.tenant_ref
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.slo_definitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.slo_definitions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_defs_tenant_isolation ON slo_management.slo_definitions;
CREATE POLICY slo_defs_tenant_isolation ON slo_management.slo_definitions
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.slo_evaluations ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.slo_evaluations FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_evals_tenant_isolation ON slo_management.slo_evaluations;
CREATE POLICY slo_evals_tenant_isolation ON slo_management.slo_evaluations
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.slo_alert_dispatches ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.slo_alert_dispatches FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_dispatches_tenant_isolation ON slo_management.slo_alert_dispatches;
CREATE POLICY slo_dispatches_tenant_isolation ON slo_management.slo_alert_dispatches
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.error_budget_freezes ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.error_budget_freezes FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_freezes_tenant_isolation ON slo_management.error_budget_freezes;
CREATE POLICY slo_freezes_tenant_isolation ON slo_management.error_budget_freezes
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.budget_overrides ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.budget_overrides FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_overrides_tenant_isolation ON slo_management.budget_overrides;
CREATE POLICY slo_overrides_tenant_isolation ON slo_management.budget_overrides
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.slo_monthly_scorecards ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.slo_monthly_scorecards FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_scorecards_tenant_isolation ON slo_management.slo_monthly_scorecards;
CREATE POLICY slo_scorecards_tenant_isolation ON slo_management.slo_monthly_scorecards
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.slo_outbox_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.slo_outbox_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_outbox_tenant_isolation ON slo_management.slo_outbox_events;
CREATE POLICY slo_outbox_tenant_isolation ON slo_management.slo_outbox_events
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

ALTER TABLE slo_management.processed_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE slo_management.processed_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS slo_processed_tenant_isolation ON slo_management.processed_events;
CREATE POLICY slo_processed_tenant_isolation ON slo_management.processed_events
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON ALL TABLES IN SCHEMA slo_management FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON slo_management.tenant_ref TO svc_slo_management;
GRANT SELECT, INSERT, UPDATE ON slo_management.slo_definitions TO svc_slo_management;
GRANT SELECT, INSERT ON slo_management.slo_evaluations TO svc_slo_management;
GRANT SELECT, INSERT, UPDATE ON slo_management.slo_alert_dispatches TO svc_slo_management;
GRANT SELECT, INSERT, UPDATE ON slo_management.error_budget_freezes TO svc_slo_management;
GRANT SELECT, INSERT, UPDATE ON slo_management.budget_overrides TO svc_slo_management;
GRANT SELECT, INSERT ON slo_management.slo_monthly_scorecards TO svc_slo_management;
GRANT SELECT, INSERT ON slo_management.slo_outbox_events TO svc_slo_management;
GRANT UPDATE (published_at) ON slo_management.slo_outbox_events TO svc_slo_management;
GRANT SELECT, INSERT ON slo_management.processed_events TO svc_slo_management;
