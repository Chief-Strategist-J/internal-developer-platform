-- migration:      20261215134100
-- description:    create automated_rollback.rollback_tenant_reasons for tenant-defined rollback reasons
-- author:         platform-core
-- date:           2026-12-15T13:41:00Z
-- reversible:     YES
-- lock_impact:    NONE
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS automated_rollback.rollback_tenant_reasons (
    tenant_id VARCHAR(128) NOT NULL,
    code VARCHAR(64) NOT NULL,
    display_name VARCHAR(128) NOT NULL,
    default_mode VARCHAR(32) NOT NULL,
    created_by VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT rollback_tenant_reasons_pkey PRIMARY KEY (tenant_id, code),
    CONSTRAINT rb_treasons_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT rb_treasons_code_ck CHECK (code ~ '^[a-z][a-z0-9_]{0,63}$'),
    CONSTRAINT rb_treasons_name_ck CHECK (display_name <> '' AND display_name = btrim(display_name)),
    CONSTRAINT rb_treasons_mode_ck CHECK (default_mode IN ('CANARY_ABORT', 'POST_PROMOTION')),
    CONSTRAINT rb_treasons_actor_ck CHECK (created_by <> '')
);

ALTER TABLE automated_rollback.rollback_tenant_reasons
    DROP CONSTRAINT IF EXISTS rb_treasons_tenant_fk;
ALTER TABLE automated_rollback.rollback_tenant_reasons
    ADD CONSTRAINT rb_treasons_tenant_fk FOREIGN KEY (tenant_id) REFERENCES automated_rollback.tenant_ref (tenant_id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE automated_rollback.rollback_tenant_reasons
    VALIDATE CONSTRAINT rb_treasons_tenant_fk;

ALTER TABLE automated_rollback.rollback_tenant_reasons ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.rollback_tenant_reasons FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_treasons_tenant_isolation ON automated_rollback.rollback_tenant_reasons;
CREATE POLICY rb_treasons_tenant_isolation ON automated_rollback.rollback_tenant_reasons
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON automated_rollback.rollback_tenant_reasons FROM PUBLIC;
GRANT SELECT, INSERT ON automated_rollback.rollback_tenant_reasons TO svc_automated_rollback;
REVOKE ALL ON automated_rollback.rollback_reasons FROM PUBLIC;
GRANT SELECT ON automated_rollback.rollback_reasons TO svc_automated_rollback;
