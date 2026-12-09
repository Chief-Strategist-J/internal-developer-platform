-- migration:      20261209150000
-- description:    per-tenant rollback settings override layer with immutable change history, FORCE RLS (Data Contract v2.0)
-- author:         platform-core
-- date:           2026-12-09T15:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- lock_impact:    CREATE TABLE only; zero contention on existing relations
-- replica_impact: negligible
-- backfill:       none
-- compatibility:  backward and forward compatible with app versions N and N-1
-- reason:         tenants override the ConfigMap rollback policy (validated against platform bounds) through the settings API
-- entity:         automated_rollback.rollback_settings, automated_rollback.rollback_settings_history
-- contract_rev:   2.0
-- lock_timeout:   3s
-- reviewers:      @platform-core, @platform-security
-- recipe:         TABLE | NOT VALID FK | VALIDATE | TRIGGER | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE TABLE IF NOT EXISTS automated_rollback.rollback_settings (
    tenant_id VARCHAR(128) NOT NULL,
    settings JSONB NOT NULL DEFAULT '{}'::jsonb,
    version BIGINT NOT NULL DEFAULT 1,
    updated_by VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT rollback_settings_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT rb_settings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT rb_settings_obj_ck CHECK (jsonb_typeof(settings) = 'object'),
    CONSTRAINT rb_settings_actor_ck CHECK (updated_by <> ''),
    CONSTRAINT rb_settings_version_ck CHECK (version >= 1)
);

ALTER TABLE automated_rollback.rollback_settings
    DROP CONSTRAINT IF EXISTS rb_settings_tenant_fk;
ALTER TABLE automated_rollback.rollback_settings
    ADD CONSTRAINT rb_settings_tenant_fk FOREIGN KEY (tenant_id) REFERENCES automated_rollback.tenant_ref (tenant_id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE automated_rollback.rollback_settings
    VALIDATE CONSTRAINT rb_settings_tenant_fk;

CREATE TABLE IF NOT EXISTS automated_rollback.rollback_settings_history (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    version BIGINT NOT NULL,
    settings JSONB NOT NULL,
    updated_by VARCHAR(128) NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT rollback_settings_history_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT rb_settings_hist_version_uq UNIQUE (tenant_id, version),
    CONSTRAINT rb_settings_hist_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT rb_settings_hist_obj_ck CHECK (jsonb_typeof(settings) = 'object')
);

ALTER TABLE automated_rollback.rollback_settings_history
    DROP CONSTRAINT IF EXISTS rb_settings_hist_tenant_fk;
ALTER TABLE automated_rollback.rollback_settings_history
    ADD CONSTRAINT rb_settings_hist_tenant_fk FOREIGN KEY (tenant_id) REFERENCES automated_rollback.tenant_ref (tenant_id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE automated_rollback.rollback_settings_history
    VALIDATE CONSTRAINT rb_settings_hist_tenant_fk;

CREATE OR REPLACE FUNCTION automated_rollback.forbid_settings_history_mutation()
RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    RAISE EXCEPTION USING ERRCODE = '23514', MESSAGE = 'rollback_settings_history is append-only';
END;
$$;

DROP TRIGGER IF EXISTS trg_rb_settings_history_immutable ON automated_rollback.rollback_settings_history;
CREATE TRIGGER trg_rb_settings_history_immutable
    BEFORE UPDATE OR DELETE ON automated_rollback.rollback_settings_history
    FOR EACH ROW EXECUTE FUNCTION automated_rollback.forbid_settings_history_mutation();

ALTER TABLE automated_rollback.rollback_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.rollback_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_settings_tenant_isolation ON automated_rollback.rollback_settings;
CREATE POLICY rb_settings_tenant_isolation ON automated_rollback.rollback_settings
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE automated_rollback.rollback_settings_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE automated_rollback.rollback_settings_history FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rb_settings_hist_tenant_isolation ON automated_rollback.rollback_settings_history;
CREATE POLICY rb_settings_hist_tenant_isolation ON automated_rollback.rollback_settings_history
    USING (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id <> '' AND tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON automated_rollback.rollback_settings FROM PUBLIC;
REVOKE ALL ON automated_rollback.rollback_settings_history FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON automated_rollback.rollback_settings TO svc_automated_rollback;
GRANT SELECT, INSERT ON automated_rollback.rollback_settings_history TO svc_automated_rollback;
