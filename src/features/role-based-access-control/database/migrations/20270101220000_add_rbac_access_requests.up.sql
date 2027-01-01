-- migration:      20270101220000
-- description:    add access request queue, tenant access settings, guest extension batches and grant revoker
-- author:         platform-core
-- date:           2027-01-01T22:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s
-- recipe:         TABLE | CONSTRAINT | RLS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE role_based_access_control.access_grants
    ADD COLUMN IF NOT EXISTS revoked_by VARCHAR(128);

CREATE TABLE IF NOT EXISTS role_based_access_control.access_requests (
    id               VARCHAR(64)  NOT NULL,
    tenant_id        VARCHAR(64)  NOT NULL,
    requester_id     VARCHAR(128) NOT NULL,
    current_roles    TEXT         NOT NULL,
    role_name        VARCHAR(64)  NOT NULL,
    target           VARCHAR(64)  NOT NULL,
    reason           TEXT         NOT NULL,
    duration_seconds INTEGER,
    status           VARCHAR(16)  NOT NULL DEFAULT 'PENDING',
    decided_by       VARCHAR(128),
    decided_at       TIMESTAMPTZ,
    decision_reason  TEXT         NOT NULL DEFAULT '',
    expires_at       TIMESTAMPTZ,
    version          BIGINT       NOT NULL DEFAULT 1,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT access_requests_pk PRIMARY KEY (id),
    CONSTRAINT access_requests_status_ck CHECK (status IN ('PENDING', 'APPROVED', 'DECLINED', 'CANCELLED', 'EXPIRED')),
    CONSTRAINT access_requests_reason_ck CHECK (btrim(reason) <> ''),
    CONSTRAINT access_requests_duration_ck CHECK (duration_seconds > 0),
    CONSTRAINT access_requests_two_person_ck CHECK (status NOT IN ('APPROVED', 'DECLINED') OR decided_by <> requester_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS access_requests_open_uq
    ON role_based_access_control.access_requests (tenant_id, requester_id, role_name, target) WHERE status = 'PENDING';
CREATE INDEX IF NOT EXISTS access_requests_page_ix
    ON role_based_access_control.access_requests (tenant_id, status, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS role_based_access_control.access_settings (
    tenant_id               VARCHAR(64)  NOT NULL,
    request_expiry_days     INTEGER,
    guest_max_lifetime_days INTEGER,
    ending_soon_days        INTEGER,
    undo_window_minutes     INTEGER,
    updated_by              VARCHAR(128) NOT NULL,
    version                 BIGINT       NOT NULL DEFAULT 1,
    created_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT access_settings_pk PRIMARY KEY (tenant_id),
    CONSTRAINT access_settings_positive_ck CHECK (request_expiry_days > 0 AND guest_max_lifetime_days > 0 AND ending_soon_days > 0 AND undo_window_minutes > 0)
);

CREATE TABLE IF NOT EXISTS role_based_access_control.access_grant_extensions (
    batch_id            VARCHAR(64)  NOT NULL,
    grant_id            VARCHAR(64)  NOT NULL,
    tenant_id           VARCHAR(64)  NOT NULL,
    previous_expires_at TIMESTAMPTZ  NOT NULL,
    new_expires_at      TIMESTAMPTZ  NOT NULL,
    created_by          VARCHAR(128) NOT NULL,
    undo_until          TIMESTAMPTZ,
    undone_at           TIMESTAMPTZ,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT access_grant_extensions_pk PRIMARY KEY (batch_id, grant_id),
    CONSTRAINT access_grant_extensions_grant_fk FOREIGN KEY (grant_id) REFERENCES role_based_access_control.access_grants(id) ON DELETE RESTRICT
);

ALTER TABLE role_based_access_control.access_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.access_requests FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS access_requests_tenant_isolation ON role_based_access_control.access_requests;
CREATE POLICY access_requests_tenant_isolation ON role_based_access_control.access_requests
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
GRANT SELECT, INSERT, UPDATE ON role_based_access_control.access_requests TO svc_rbac;

ALTER TABLE role_based_access_control.access_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.access_settings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS access_settings_tenant_isolation ON role_based_access_control.access_settings;
CREATE POLICY access_settings_tenant_isolation ON role_based_access_control.access_settings
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
GRANT SELECT, INSERT, UPDATE ON role_based_access_control.access_settings TO svc_rbac;

ALTER TABLE role_based_access_control.access_grant_extensions ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.access_grant_extensions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS access_grant_extensions_tenant_isolation ON role_based_access_control.access_grant_extensions;
CREATE POLICY access_grant_extensions_tenant_isolation ON role_based_access_control.access_grant_extensions
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
GRANT SELECT, INSERT, UPDATE ON role_based_access_control.access_grant_extensions TO svc_rbac;
