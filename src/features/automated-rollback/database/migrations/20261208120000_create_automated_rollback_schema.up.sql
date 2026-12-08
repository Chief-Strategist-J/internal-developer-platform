-- migration:      20261208120000
-- description:    create automated_rollback schema, tenant_ref, rollback_events, service_freezes, outbox, and RLS per Data Contract v2.0
-- author:         platform-core
-- date:           2026-12-08T12:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE SCHEMA and new tables only; zero contention on existing relations
-- replica_impact: negligible (empty tables and metadata DDL only)
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         durable PostgreSQL backing for Automated Rollback ledger, SHA freeze, repeat-rollback breaker, and transactional outbox
-- entity:         automated_rollback.rollback_events, automated_rollback.service_freezes
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         SCHEMA | TABLE | NOT VALID FK | VALIDATE | TRIGGER | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS automated_rollback;

CREATE TABLE IF NOT EXISTS automated_rollback.tenant_ref (
    tenant_id VARCHAR(128) PRIMARY KEY CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS automated_rollback.rollback_events (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    service_name VARCHAR(128) NOT NULL,
    rollout_id VARCHAR(128) NOT NULL,
    aborted_sha VARCHAR(64) NOT NULL,
    target_sha VARCHAR(64) NOT NULL,
    mode VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'DETECTED',
    reason TEXT NOT NULL,
    revert_pr_url TEXT NOT NULL DEFAULT '',
    argocd_synced_sha VARCHAR(64) NOT NULL DEFAULT '',
    quarantined_pod VARCHAR(128) NOT NULL DEFAULT '',
    forensic_bundle_ref TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT rollback_events_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT rb_events_tenant_id_uq UNIQUE (tenant_id, id),
    CONSTRAINT rb_events_public_id_uq UNIQUE (tenant_id, public_id),
    CONSTRAINT rb_events_public_id_fmt_ck CHECK (public_id ~ '^rbevt_[0-9a-f]{24,32}$'),
    CONSTRAINT rb_events_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT rb_events_service_len_ck CHECK (service_name <> '' AND service_name = lower(btrim(service_name))),
    CONSTRAINT rb_events_rollout_ck CHECK (rollout_id <> '' AND rollout_id = btrim(rollout_id)),
    CONSTRAINT rb_events_sha_len_ck CHECK (aborted_sha <> '' AND aborted_sha = lower(btrim(aborted_sha))),
    CONSTRAINT rb_events_target_sha_ck CHECK (target_sha <> '' AND target_sha = lower(btrim(target_sha))),
    CONSTRAINT rb_events_mode_ck CHECK (mode IN ('CANARY_ABORT', 'POST_PROMOTION')),
    CONSTRAINT rb_events_status_ck CHECK (status IN ('DETECTED', 'PAUSED_INCONCLUSIVE', 'ABORTING', 'ABORTED', 'REVERT_PR_OPENED', 'ROLLED_BACK', 'FAILED')),
    CONSTRAINT rb_events_version_ck CHECK (version >= 1)
);

ALTER TABLE automated_rollback.rollback_events
    DROP CONSTRAINT IF EXISTS rb_events_tenant_fk;
ALTER TABLE automated_rollback.rollback_events
    ADD CONSTRAINT rb_events_tenant_fk FOREIGN KEY (tenant_id) REFERENCES automated_rollback.tenant_ref (tenant_id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE automated_rollback.rollback_events
    VALIDATE CONSTRAINT rb_events_tenant_fk;

CREATE INDEX IF NOT EXISTS idx_rb_events_tenant_service_created
    ON automated_rollback.rollback_events (tenant_id, service_name, created_at DESC);

CREATE TABLE IF NOT EXISTS automated_rollback.service_freezes (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    service_name VARCHAR(128) NOT NULL,
    frozen_until_new_sha BOOLEAN NOT NULL DEFAULT FALSE,
    last_rolled_back_sha VARCHAR(64) NOT NULL DEFAULT '',
    rolled_back_shas JSONB NOT NULL DEFAULT '[]'::jsonb,
    rollback_count_in_window INTEGER NOT NULL DEFAULT 0,
    window_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    breaker_state VARCHAR(32) NOT NULL DEFAULT 'CLOSED',
    last_reset_by VARCHAR(128) NOT NULL DEFAULT '',
    last_reset_reason TEXT NOT NULL DEFAULT '',
    correlation_id UUID NOT NULL DEFAULT gen_random_uuid(),
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT service_freezes_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT rb_freezes_tenant_service_uq UNIQUE (tenant_id, service_name),
    CONSTRAINT rb_freezes_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT rb_freezes_service_ck CHECK (service_name <> '' AND service_name = lower(btrim(service_name))),
    CONSTRAINT rb_freezes_shas_arr_ck CHECK (jsonb_typeof(rolled_back_shas) = 'array'),
    CONSTRAINT rb_freezes_count_ck CHECK (rollback_count_in_window >= 0),
    CONSTRAINT rb_freezes_breaker_ck CHECK (breaker_state IN ('CLOSED', 'OPEN')),
    CONSTRAINT rb_freezes_version_ck CHECK (version >= 1)
);

ALTER TABLE automated_rollback.service_freezes
    DROP CONSTRAINT IF EXISTS rb_freezes_tenant_fk;
ALTER TABLE automated_rollback.service_freezes
    ADD CONSTRAINT rb_freezes_tenant_fk FOREIGN KEY (tenant_id) REFERENCES automated_rollback.tenant_ref (tenant_id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE automated_rollback.service_freezes
    VALIDATE CONSTRAINT rb_freezes_tenant_fk;

CREATE TABLE IF NOT EXISTS automated_rollback.outbox (
    id VARCHAR(128) PRIMARY KEY CHECK (id <> ''),
    aggregate_id VARCHAR(128) NOT NULL CHECK (aggregate_id <> ''),
    event_type VARCHAR(128) NOT NULL CHECK (event_type <> ''),
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS automated_rollback.processed_events (
    event_id VARCHAR(128) PRIMARY KEY CHECK (event_id <> ''),
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE OR REPLACE FUNCTION automated_rollback.forbid_immutable_columns()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'id is immutable';
    END IF;
    IF NEW.tenant_id IS DISTINCT FROM OLD.tenant_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'tenant_id is immutable';
    END IF;
    IF NEW.correlation_id IS DISTINCT FROM OLD.correlation_id THEN
        RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'correlation_id is immutable';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_rb_events_immutable ON automated_rollback.rollback_events;
CREATE TRIGGER trg_rb_events_immutable
    BEFORE UPDATE ON automated_rollback.rollback_events
    FOR EACH ROW EXECUTE FUNCTION automated_rollback.forbid_immutable_columns();

DROP TRIGGER IF EXISTS trg_rb_freezes_immutable ON automated_rollback.service_freezes;
CREATE TRIGGER trg_rb_freezes_immutable
    BEFORE UPDATE ON automated_rollback.service_freezes
    FOR EACH ROW EXECUTE FUNCTION automated_rollback.forbid_immutable_columns();

ALTER TABLE automated_rollback.rollback_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.rollback_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_events_tenant_isolation ON automated_rollback.rollback_events;
CREATE POLICY rb_events_tenant_isolation ON automated_rollback.rollback_events
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

ALTER TABLE automated_rollback.service_freezes ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.service_freezes FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_freezes_tenant_isolation ON automated_rollback.service_freezes;
CREATE POLICY rb_freezes_tenant_isolation ON automated_rollback.service_freezes
    USING (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform')
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true) OR current_setting('app.statement_scope', true) = 'platform');

GRANT USAGE ON SCHEMA automated_rollback TO svc_automated_rollback;
GRANT SELECT, INSERT ON automated_rollback.tenant_ref TO svc_automated_rollback;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.rollback_events TO svc_automated_rollback;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.service_freezes TO svc_automated_rollback;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.outbox TO svc_automated_rollback;
GRANT SELECT, INSERT ON automated_rollback.processed_events TO svc_automated_rollback;
