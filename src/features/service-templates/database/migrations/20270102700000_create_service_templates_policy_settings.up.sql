-- migration:      20270102700000
-- description:    create per-tenant service template policy settings with FORCE row level security
-- author:         platform-core
-- date:           2027-01-02T00:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | TRIGGER | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS service_templates.policy_settings (
    tenant_id VARCHAR(128) NOT NULL,
    settings JSONB NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT st_policy_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT st_policy_settings_tenant_fk FOREIGN KEY (tenant_id) REFERENCES service_templates.tenant_ref (tenant_id) ON DELETE RESTRICT,
    CONSTRAINT st_policy_settings_json_ck CHECK (jsonb_typeof(settings) = 'object'),
    CONSTRAINT st_policy_settings_version_ck CHECK (version >= 1)
);

DROP TRIGGER IF EXISTS st_require_active_tenant_tg ON service_templates.policy_settings;
CREATE TRIGGER st_require_active_tenant_tg BEFORE INSERT OR UPDATE ON service_templates.policy_settings
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_require_active_tenant();

DROP TRIGGER IF EXISTS st_policy_settings_ver_tg ON service_templates.policy_settings;
CREATE TRIGGER st_policy_settings_ver_tg BEFORE UPDATE ON service_templates.policy_settings
    FOR EACH ROW EXECUTE FUNCTION service_templates.st_bump_version_and_updated_at();

ALTER TABLE service_templates.policy_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_templates.policy_settings FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS st_policy_settings_tenant_isolation ON service_templates.policy_settings;
CREATE POLICY st_policy_settings_tenant_isolation ON service_templates.policy_settings
    FOR ALL TO svc_service_templates
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', false), ''));

REVOKE ALL ON service_templates.policy_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON service_templates.policy_settings TO svc_service_templates;
