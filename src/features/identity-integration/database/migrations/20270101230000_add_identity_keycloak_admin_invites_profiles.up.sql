-- migration:      20270101230000
-- description:    add keycloak admin connection, member invites and directory profiles
-- author:         platform-core
-- date:           2027-01-01T23:00:00Z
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

CREATE TABLE IF NOT EXISTS identity_integration.identity_idp_admin (
    tenant_id             VARCHAR(128) NOT NULL,
    base_url              TEXT         NOT NULL,
    realm                 VARCHAR(255) NOT NULL,
    client_id             VARCHAR(255) NOT NULL,
    secret_ref            TEXT         NOT NULL,
    invite_lifetime_hours INTEGER,
    correlation_id UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     TEXT         NOT NULL,
    version        BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_idp_admin_pk PRIMARY KEY (tenant_id),
    CONSTRAINT identity_idp_admin_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT identity_idp_admin_lifetime_ck CHECK (invite_lifetime_hours > 0)
);

CREATE TABLE IF NOT EXISTS identity_integration.identity_invites (
    tenant_id      VARCHAR(128) NOT NULL,
    id             VARCHAR(128) NOT NULL,
    email          VARCHAR(320) NOT NULL,
    role_name      VARCHAR(128) NOT NULL,
    idp_user_id    VARCHAR(255) NOT NULL,
    sent_at        TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    correlation_id UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     TEXT         NOT NULL,
    version        BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_invites_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_invites_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT identity_invites_email_uq UNIQUE (tenant_id, email)
);

CREATE TABLE IF NOT EXISTS identity_integration.identity_member_profiles (
    tenant_id      VARCHAR(128) NOT NULL,
    user_id        VARCHAR(128) NOT NULL,
    title          VARCHAR(160),
    team           VARCHAR(160),
    manager_id     VARCHAR(128),
    location       VARCHAR(160),
    timezone       VARCHAR(64),
    joined_on      DATE,
    correlation_id UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by     TEXT         NOT NULL,
    version        BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_member_profiles_pk PRIMARY KEY (tenant_id, user_id),
    CONSTRAINT identity_member_profiles_user_fk FOREIGN KEY (tenant_id, user_id) REFERENCES identity_integration.identity_users(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT identity_member_profiles_manager_fk FOREIGN KEY (tenant_id, manager_id) REFERENCES identity_integration.identity_users(tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT identity_member_profiles_manager_ck CHECK (manager_id <> user_id)
);

ALTER TABLE identity_integration.identity_idp_admin ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_idp_admin FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_idp_admin_tenant ON identity_integration.identity_idp_admin;
CREATE POLICY p_id_idp_admin_tenant ON identity_integration.identity_idp_admin USING (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE identity_integration.identity_invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_invites FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_invites_tenant ON identity_integration.identity_invites;
CREATE POLICY p_id_invites_tenant ON identity_integration.identity_invites USING (tenant_id = current_setting('app.current_tenant_id', true));

ALTER TABLE identity_integration.identity_member_profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_member_profiles FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_member_profiles_tenant ON identity_integration.identity_member_profiles;
CREATE POLICY p_id_member_profiles_tenant ON identity_integration.identity_member_profiles USING (tenant_id = current_setting('app.current_tenant_id', true));

GRANT SELECT, INSERT, UPDATE ON identity_integration.identity_idp_admin TO svc_identity_integration;
GRANT SELECT, INSERT, UPDATE, DELETE ON identity_integration.identity_invites TO svc_identity_integration;
GRANT SELECT, INSERT, UPDATE ON identity_integration.identity_member_profiles TO svc_identity_integration;
