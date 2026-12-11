-- migration:      20261212100200
-- description:    create append-only audit_events ledger with RLS and mutation-rejecting triggers
-- author:         platform-core
-- date:           2026-12-12T10:02:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | TRIGGER | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS platform_audit_trail.audit_events (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    source VARCHAR(128) NOT NULL,
    subject VARCHAR(255),
    correlation_id VARCHAR(128),
    causation_id VARCHAR(128),
    tier SMALLINT NOT NULL,
    actor_subject_id VARCHAR(255) NOT NULL,
    action_verb VARCHAR(64) NOT NULL,
    target_type VARCHAR(128) NOT NULL,
    target_id VARCHAR(255) NOT NULL,
    outcome_status VARCHAR(32) NOT NULL,
    payload JSONB NOT NULL,
    headers JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    occurred_at_ns BIGINT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT audit_events_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT audit_events_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT audit_events_type_ck CHECK (event_type <> '' AND event_type = btrim(event_type)),
    CONSTRAINT audit_events_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT audit_events_source_ck CHECK (source <> '' AND source = btrim(source)),
    CONSTRAINT audit_events_actor_subject_id_ck CHECK (actor_subject_id <> '' AND actor_subject_id = btrim(actor_subject_id)),
    CONSTRAINT audit_events_action_verb_ck CHECK (action_verb <> '' AND action_verb = btrim(action_verb)),
    CONSTRAINT audit_events_target_type_ck CHECK (target_type <> '' AND target_type = btrim(target_type)),
    CONSTRAINT audit_events_target_id_ck CHECK (target_id <> '' AND target_id = btrim(target_id)),
    CONSTRAINT audit_events_tier_ck CHECK (tier IN (0, 1)),
    CONSTRAINT audit_events_outcome_ck CHECK (outcome_status IN ('success', 'failure', 'denied')),
    CONSTRAINT audit_events_subject_ck CHECK (subject IS NULL OR (subject <> '' AND subject = btrim(subject))),
    CONSTRAINT audit_events_correlation_ck CHECK (correlation_id IS NULL OR (correlation_id <> '' AND correlation_id = btrim(correlation_id))),
    CONSTRAINT audit_events_causation_ck CHECK (causation_id IS NULL OR (causation_id <> '' AND causation_id = btrim(causation_id))),
    CONSTRAINT audit_events_payload_ck CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT audit_events_headers_ck CHECK (jsonb_typeof(headers) = 'object' AND headers->>'schema_version' ~ '^v[0-9]+$')
);

CREATE INDEX IF NOT EXISTS idx_audit_events_tenant_time
    ON platform_audit_trail.audit_events (tenant_id, occurred_at, id);

ALTER TABLE platform_audit_trail.audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_trail.audit_events FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS audit_events_select_isolation ON platform_audit_trail.audit_events;
CREATE POLICY audit_events_select_isolation ON platform_audit_trail.audit_events
    FOR SELECT TO svc_platform_audit_trail
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_events_insert_isolation ON platform_audit_trail.audit_events;
CREATE POLICY audit_events_insert_isolation ON platform_audit_trail.audit_events
    FOR INSERT TO svc_platform_audit_trail
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS audit_events_relay_select ON platform_audit_trail.audit_events;
CREATE POLICY audit_events_relay_select ON platform_audit_trail.audit_events
    FOR SELECT TO svc_platform_audit_trail_relay
    USING (true);

DROP POLICY IF EXISTS audit_events_relay_insert ON platform_audit_trail.audit_events;
CREATE POLICY audit_events_relay_insert ON platform_audit_trail.audit_events
    FOR INSERT TO svc_platform_audit_trail_relay
    WITH CHECK (true);

DROP TRIGGER IF EXISTS audit_events_no_update ON platform_audit_trail.audit_events;
CREATE TRIGGER audit_events_no_update
    BEFORE UPDATE ON platform_audit_trail.audit_events
    FOR EACH ROW EXECUTE FUNCTION platform_audit_trail.audit_reject_mutation();

DROP TRIGGER IF EXISTS audit_events_no_delete ON platform_audit_trail.audit_events;
CREATE TRIGGER audit_events_no_delete
    BEFORE DELETE ON platform_audit_trail.audit_events
    FOR EACH ROW EXECUTE FUNCTION platform_audit_trail.audit_reject_mutation();

DROP TRIGGER IF EXISTS audit_events_no_truncate ON platform_audit_trail.audit_events;
CREATE TRIGGER audit_events_no_truncate
    BEFORE TRUNCATE ON platform_audit_trail.audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform_audit_trail.audit_reject_mutation();

REVOKE ALL ON platform_audit_trail.audit_events FROM PUBLIC;

GRANT SELECT, INSERT ON platform_audit_trail.audit_events TO svc_platform_audit_trail, svc_platform_audit_trail_relay;
