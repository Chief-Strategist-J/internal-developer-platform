-- migration:      20270101180000
-- description:    create platform_audit_trail.retention_settings per-tenant audit retention, no default row, with FORCE row level security
-- author:         platform-core
-- date:           2027-01-01T15:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table only)
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | FORCE RLS | GRANT

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS platform_audit_trail.retention_settings (
    tenant_id VARCHAR(128) NOT NULL,
    retention_days INTEGER NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT audit_retention_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT audit_retention_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT audit_retention_days_ck CHECK (retention_days >= 1),
    CONSTRAINT audit_retention_version_ck CHECK (version >= 1)
);

ALTER TABLE platform_audit_trail.retention_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit_trail.retention_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS retention_settings_tenant_isolation ON platform_audit_trail.retention_settings;
CREATE POLICY retention_settings_tenant_isolation ON platform_audit_trail.retention_settings
    TO svc_platform_audit_trail
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON platform_audit_trail.retention_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON platform_audit_trail.retention_settings TO svc_platform_audit_trail;
