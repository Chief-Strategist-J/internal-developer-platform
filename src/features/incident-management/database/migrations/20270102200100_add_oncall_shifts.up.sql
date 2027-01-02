-- migration:      20270102200100
-- description:    add native on-call shifts (BR-ONC-02)
-- author:         platform-core
-- date:           2027-01-02T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | INDEX | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS incident_management.oncall_shifts (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    user_id VARCHAR(128) NOT NULL,
    role VARCHAR(16) NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    created_by VARCHAR(128) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT oncall_shifts_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT oncall_shifts_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT oncall_shifts_user_ck CHECK (user_id <> ''),
    CONSTRAINT oncall_shifts_role_ck CHECK (role IN ('primary', 'secondary', 'lead')),
    CONSTRAINT oncall_shifts_window_ck CHECK (ends_at > starts_at)
);

CREATE INDEX IF NOT EXISTS idx_oncall_shifts_window
    ON incident_management.oncall_shifts (tenant_id, ends_at, starts_at);

ALTER TABLE incident_management.oncall_shifts ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_management.oncall_shifts FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS oncall_shifts_tenant ON incident_management.oncall_shifts;
CREATE POLICY oncall_shifts_tenant ON incident_management.oncall_shifts
    FOR ALL TO svc_incident_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON incident_management.oncall_shifts FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON incident_management.oncall_shifts TO svc_incident_management;
