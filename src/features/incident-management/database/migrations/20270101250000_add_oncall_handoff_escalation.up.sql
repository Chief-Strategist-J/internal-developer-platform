-- migration:      20270101250000
-- description:    add tenant handoff escalation settings and escalation marks (BR-INC-05), no default row
-- author:         platform-core
-- date:           2027-01-01T20:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (new table, nullable columns)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | COLUMN | INDEX | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS incident_management.oncall_handoff_settings (
    tenant_id VARCHAR(128) NOT NULL,
    grace_minutes INTEGER NOT NULL,
    notify_target VARCHAR(128) NOT NULL,
    version INTEGER NOT NULL,
    updated_by VARCHAR(128) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT oncall_handoff_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT oncall_handoff_settings_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT oncall_handoff_settings_grace_ck CHECK (grace_minutes >= 1),
    CONSTRAINT oncall_handoff_settings_target_ck CHECK (notify_target <> ''),
    CONSTRAINT oncall_handoff_settings_version_ck CHECK (version >= 1)
);

ALTER TABLE incident_management.oncall_handoffs ADD COLUMN IF NOT EXISTS escalated_at TIMESTAMPTZ;
ALTER TABLE incident_management.oncall_handoffs ADD COLUMN IF NOT EXISTS escalation_tried_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_oncall_handoffs_unescalated
    ON incident_management.oncall_handoffs (tenant_id, created_at)
    WHERE state = 'submitted' AND escalated_at IS NULL;

ALTER TABLE incident_management.oncall_handoff_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.oncall_handoff_settings FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS oncall_handoff_settings_tenant ON incident_management.oncall_handoff_settings;
CREATE POLICY oncall_handoff_settings_tenant ON incident_management.oncall_handoff_settings
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS oncall_handoff_settings_worker ON incident_management.oncall_handoff_settings;
CREATE POLICY oncall_handoff_settings_worker ON incident_management.oncall_handoff_settings
    FOR SELECT TO svc_incident_management_worker USING (true);

DROP POLICY IF EXISTS oncall_handoffs_worker ON incident_management.oncall_handoffs;
CREATE POLICY oncall_handoffs_worker ON incident_management.oncall_handoffs
    FOR SELECT TO svc_incident_management_worker USING (true);

REVOKE ALL ON incident_management.oncall_handoff_settings FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE ON incident_management.oncall_handoff_settings TO svc_incident_management;
GRANT SELECT ON incident_management.oncall_handoff_settings, incident_management.oncall_handoffs TO svc_incident_management_worker;
GRANT UPDATE (escalated_at, escalation_tried_at) ON incident_management.oncall_handoffs TO svc_incident_management;
