-- migration:      20270101260000
-- description:    add member offboarding records with handover choices and a due index
-- author:         platform-core
-- date:           2027-01-01T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | CONSTRAINT | INDEX | RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS identity_integration.identity_offboardings (
    tenant_id      VARCHAR(128) NOT NULL,
    id             VARCHAR(128) NOT NULL,
    user_id        VARCHAR(128) NOT NULL,
    status         VARCHAR(32)  NOT NULL,
    execute_at     TIMESTAMPTZ  NOT NULL,
    transfers      JSONB        NOT NULL DEFAULT '[]'::jsonb,
    failed_step    TEXT         NOT NULL DEFAULT '',
    failure        TEXT         NOT NULL DEFAULT '',
    cancel_reason  TEXT         NOT NULL DEFAULT '',
    correlation_id UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     TEXT         NOT NULL,
    version        BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_offboardings_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_offboardings_user_uk UNIQUE (tenant_id, user_id),
    CONSTRAINT identity_offboardings_user_fk FOREIGN KEY (tenant_id, user_id) REFERENCES identity_integration.identity_users(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT identity_offboardings_status_ck CHECK (status IN ('SCHEDULED', 'RUNNING', 'COMPLETED', 'PARTIAL_FAILED', 'CANCELLED'))
);

CREATE INDEX IF NOT EXISTS identity_offboardings_due_idx ON identity_integration.identity_offboardings (execute_at) WHERE status = 'SCHEDULED';

ALTER TABLE identity_integration.identity_offboardings ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_offboardings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_offboardings_tenant ON identity_integration.identity_offboardings;
CREATE POLICY p_id_offboardings_tenant ON identity_integration.identity_offboardings
    USING ((tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')) OR (current_setting('app.statement_scope', true) = 'platform' AND pg_has_role(current_user, 'svc_platform_worker', 'MEMBER')))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

GRANT SELECT, INSERT, UPDATE ON identity_integration.identity_offboardings TO svc_identity_integration;
GRANT SELECT ON identity_integration.identity_offboardings TO svc_platform_worker;
