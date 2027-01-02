-- migration:      20270102830100
-- description:    create audit_outbox with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T23:30:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS centralized_observability.audit_outbox (
    tenant_id VARCHAR(128) NOT NULL,
    id UUID NOT NULL,
    actor_id VARCHAR(255) NOT NULL,
    verb VARCHAR(128) NOT NULL,
    target_type VARCHAR(128) NOT NULL,
    target_id VARCHAR(255) NOT NULL,
    headers JSONB NOT NULL DEFAULT jsonb_strip_nulls(jsonb_build_object('traceparent', NULLIF(current_setting('app.traceparent', true), ''))),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    CONSTRAINT audit_outbox_pk PRIMARY KEY (tenant_id, id)
);

CREATE INDEX IF NOT EXISTS idx_audit_outbox_unpublished
    ON centralized_observability.audit_outbox (attempts, occurred_at, id) WHERE published_at IS NULL;

ALTER TABLE centralized_observability.audit_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE centralized_observability.audit_outbox FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS audit_outbox_tenant ON centralized_observability.audit_outbox;
CREATE POLICY audit_outbox_tenant ON centralized_observability.audit_outbox
    FOR ALL TO svc_centralized_observability
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON centralized_observability.audit_outbox FROM PUBLIC;
GRANT SELECT, INSERT ON centralized_observability.audit_outbox TO svc_centralized_observability;
GRANT UPDATE (published_at, attempts) ON centralized_observability.audit_outbox TO svc_centralized_observability;

GRANT USAGE ON SCHEMA centralized_observability TO svc_platform_worker;
DROP POLICY IF EXISTS audit_outbox_relay ON centralized_observability.audit_outbox;
CREATE POLICY audit_outbox_relay ON centralized_observability.audit_outbox
    FOR SELECT TO svc_platform_worker USING (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER'));
GRANT SELECT ON centralized_observability.audit_outbox TO svc_platform_worker;
