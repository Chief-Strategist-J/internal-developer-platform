-- migration:      20270102200000
-- description:    add the tenant on-call provider settings (BR-ONC-01), no default row
-- author:         platform-core
-- date:           2027-01-02T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS incident_management.oncall_settings (
    tenant_id VARCHAR(128) NOT NULL,
    provider VARCHAR(16) NOT NULL,
    quiet_start VARCHAR(5) NOT NULL,
    quiet_end VARCHAR(5) NOT NULL,
    time_zone VARCHAR(128) NOT NULL,
    secondary_delay_minutes INTEGER,
    pagerduty_policy_id VARCHAR(128) NOT NULL,
    pagerduty_token_ref VARCHAR(256) NOT NULL,
    version INTEGER NOT NULL,
    updated_by VARCHAR(128) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT oncall_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT oncall_settings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT oncall_settings_provider_ck CHECK (provider IN ('PAGERDUTY_SYNC', 'NATIVE')),
    CONSTRAINT oncall_settings_quiet_ck CHECK (quiet_start <> quiet_end),
    CONSTRAINT oncall_settings_delay_ck CHECK (secondary_delay_minutes IS NULL OR secondary_delay_minutes >= 1),
    CONSTRAINT oncall_settings_pagerduty_ck CHECK (provider <> 'PAGERDUTY_SYNC' OR (pagerduty_policy_id <> '' AND pagerduty_token_ref <> '')),
    CONSTRAINT oncall_settings_version_ck CHECK (version >= 1)
);

ALTER TABLE incident_management.oncall_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.oncall_settings FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS oncall_settings_tenant ON incident_management.oncall_settings;
CREATE POLICY oncall_settings_tenant ON incident_management.oncall_settings
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON incident_management.oncall_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON incident_management.oncall_settings TO svc_incident_management;
