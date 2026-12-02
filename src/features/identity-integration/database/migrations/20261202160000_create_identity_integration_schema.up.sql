-- migration:      20261202160000
-- description:    create identity_integration schema and critical tables per Data Contract v2.0 I-A.3
-- author:         platform-security
-- date:           2026-12-02T16:00:00Z
-- reversible:     YES
-- lock_risk:      LOW
-- rows_affected:  schema only
-- reason:         durable OIDC issuers, (iss, sub) users, sessions, group mappings, CI trust, WIF, and outbox
-- entity:         identity_integration
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         SCHEMA | TABLE | TRIGGER | CONSTRAINT | RLS

SET lock_timeout = '3s';
SET statement_timeout = '5min';

CREATE SCHEMA IF NOT EXISTS identity_integration;

CREATE TABLE IF NOT EXISTS identity_integration.tenant_ref (
    tenant_id  VARCHAR(128) PRIMARY KEY CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    status     VARCHAR(32)  NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE OR REPLACE FUNCTION identity_integration.enforce_immutable_identity()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.id <> OLD.id OR NEW.public_id <> OLD.public_id OR NEW.tenant_id <> OLD.tenant_id OR NEW.correlation_id <> OLD.correlation_id THEN
        RAISE EXCEPTION 'DC-21 violation: immutable identity columns (id, public_id, tenant_id, correlation_id) cannot be modified';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TABLE IF NOT EXISTS identity_integration.identity_issuers (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    issuer_url         VARCHAR(512) NOT NULL,
    client_id          VARCHAR(255) NOT NULL,
    allowed_algs       TEXT         NOT NULL DEFAULT 'RS256,ES256',
    mfa_required_prod  BOOLEAN      NOT NULL DEFAULT TRUE,
    external_party     BOOLEAN      NOT NULL DEFAULT FALSE,
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         TEXT         NOT NULL DEFAULT 'system',
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_issuers_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_issuers_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT identity_issuers_url_uk UNIQUE (tenant_id, issuer_url),
    CONSTRAINT is_iss_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_iss_alg_nonempty_ck CHECK (allowed_algs <> '' AND allowed_algs NOT ILIKE '%none%' AND allowed_algs NOT ILIKE '%HS%')
);

ALTER TABLE identity_integration.identity_issuers ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_issuers FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_issuers_tenant ON identity_integration.identity_issuers;
CREATE POLICY p_id_issuers_tenant ON identity_integration.identity_issuers USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_users (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    issuer             VARCHAR(512) NOT NULL,
    subject            VARCHAR(255) NOT NULL,
    email              VARCHAR(320) NOT NULL DEFAULT '',
    display_name       VARCHAR(255) NOT NULL DEFAULT '',
    status             VARCHAR(32)  NOT NULL DEFAULT 'PENDING_APPROVAL',
    groups_csv         TEXT         NOT NULL DEFAULT '',
    roles_csv          TEXT         NOT NULL DEFAULT '',
    approved_by        VARCHAR(128) NOT NULL DEFAULT '',
    idempotency_key    VARCHAR(128) NOT NULL DEFAULT '',
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         TEXT         NOT NULL DEFAULT 'system',
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_users_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_users_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT identity_users_iss_sub_uk UNIQUE (tenant_id, issuer, subject),
    CONSTRAINT is_usr_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_usr_status_ck CHECK (status IN ('PENDING_APPROVAL', 'ACTIVE', 'SUSPENDED'))
);

DROP TRIGGER IF EXISTS trg_id_users_immutable_identity ON identity_integration.identity_users;
CREATE TRIGGER trg_id_users_immutable_identity BEFORE UPDATE ON identity_integration.identity_users FOR EACH ROW EXECUTE FUNCTION identity_integration.enforce_immutable_identity();
ALTER TABLE identity_integration.identity_users ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_users FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_users_tenant ON identity_integration.identity_users;
CREATE POLICY p_id_users_tenant ON identity_integration.identity_users USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_sessions (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    user_id            VARCHAR(128) NOT NULL,
    issuer             VARCHAR(512) NOT NULL,
    subject            VARCHAR(255) NOT NULL,
    acr                VARCHAR(128) NOT NULL DEFAULT '',
    amr                VARCHAR(255) NOT NULL DEFAULT '',
    groups_snapshot    TEXT         NOT NULL DEFAULT '',
    stepup_at          TIMESTAMPTZ,
    revoked_at         TIMESTAMPTZ,
    revoke_reason      TEXT         NOT NULL DEFAULT '',
    expires_at         TIMESTAMPTZ  NOT NULL,
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         TEXT         NOT NULL DEFAULT 'system',
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_sessions_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_sessions_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT is_sess_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT
);

ALTER TABLE identity_integration.identity_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_sessions FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_sessions_tenant ON identity_integration.identity_sessions;
CREATE POLICY p_id_sessions_tenant ON identity_integration.identity_sessions USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_group_mappings (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    group_id           VARCHAR(255) NOT NULL,
    role_name          VARCHAR(128) NOT NULL,
    scope              VARCHAR(128) NOT NULL,
    status             VARCHAR(32)  NOT NULL DEFAULT 'PENDING_APPROVAL',
    approved_by        VARCHAR(128) NOT NULL DEFAULT '',
    idempotency_key    VARCHAR(128) NOT NULL DEFAULT '',
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         TEXT         NOT NULL DEFAULT 'system',
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_group_mappings_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_group_mappings_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT is_map_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_map_no_prod_write_ck CHECK (role_name NOT ILIKE '%prod-write%' AND role_name NOT ILIKE '%prod_admin%')
);

ALTER TABLE identity_integration.identity_group_mappings ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_group_mappings FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_mappings_tenant ON identity_integration.identity_group_mappings;
CREATE POLICY p_id_mappings_tenant ON identity_integration.identity_group_mappings USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_ci_trusts (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    service_name       VARCHAR(255) NOT NULL,
    environment        VARCHAR(64)  NOT NULL,
    repository_id      VARCHAR(255) NOT NULL,
    owner_id_condition VARCHAR(255) NOT NULL,
    protected_refs     VARCHAR(255) NOT NULL DEFAULT '',
    status             VARCHAR(32)  NOT NULL DEFAULT 'PENDING_APPROVAL',
    approved_by        VARCHAR(128) NOT NULL DEFAULT '',
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         TEXT         NOT NULL DEFAULT 'system',
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_ci_trusts_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_ci_trusts_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT is_ci_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT,
    CONSTRAINT is_ci_owner_cond_ck CHECK (owner_id_condition <> '' AND repository_id <> '')
);

ALTER TABLE identity_integration.identity_ci_trusts ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_ci_trusts FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_ci_tenant ON identity_integration.identity_ci_trusts;
CREATE POLICY p_id_ci_tenant ON identity_integration.identity_ci_trusts USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_workload_identities (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    app_name           VARCHAR(128) NOT NULL,
    env_uid            VARCHAR(128) NOT NULL,
    k8s_sa             VARCHAR(255) NOT NULL,
    gcp_sa             VARCHAR(255) NOT NULL DEFAULT '',
    spiffe_id          VARCHAR(512) NOT NULL DEFAULT '',
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by         TEXT         NOT NULL DEFAULT 'system',
    version            BIGINT       NOT NULL DEFAULT 1,
    CONSTRAINT identity_workload_identities_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_workload_identities_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT identity_wif_app_env_uk UNIQUE (tenant_id, app_name, env_uid),
    CONSTRAINT is_wif_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT
);

ALTER TABLE identity_integration.identity_workload_identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_workload_identities FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_wif_tenant ON identity_integration.identity_workload_identities;
CREATE POLICY p_id_wif_tenant ON identity_integration.identity_workload_identities USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_audit_events (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    public_id          VARCHAR(128) NOT NULL,
    actor_id           VARCHAR(255) NOT NULL,
    event_type         VARCHAR(128) NOT NULL,
    target_ref         VARCHAR(255) NOT NULL DEFAULT '',
    detail             TEXT         NOT NULL DEFAULT '',
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT identity_audit_events_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT identity_audit_events_public_id_uk UNIQUE (tenant_id, public_id),
    CONSTRAINT is_audit_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT
);

ALTER TABLE identity_integration.identity_audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_audit_events FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_audit_tenant ON identity_integration.identity_audit_events;
CREATE POLICY p_id_audit_tenant ON identity_integration.identity_audit_events USING (tenant_id = current_setting('app.current_tenant_id', true));

CREATE TABLE IF NOT EXISTS identity_integration.identity_outbox (
    tenant_id          VARCHAR(128) NOT NULL,
    id                 VARCHAR(128) NOT NULL CHECK (id <> ''),
    topic              VARCHAR(128) NOT NULL,
    payload            TEXT         NOT NULL,
    published          BOOLEAN      NOT NULL DEFAULT FALSE,
    correlation_id     UUID         NOT NULL DEFAULT gen_random_uuid(),
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT identity_outbox_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT is_outbox_tenant_fk FOREIGN KEY (tenant_id) REFERENCES identity_integration.tenant_ref(tenant_id) ON DELETE RESTRICT
);

ALTER TABLE identity_integration.identity_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_integration.identity_outbox FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS p_id_outbox_tenant ON identity_integration.identity_outbox;
CREATE POLICY p_id_outbox_tenant ON identity_integration.identity_outbox USING (tenant_id = current_setting('app.current_tenant_id', true));

GRANT USAGE ON SCHEMA identity_integration TO svc_identity_integration;
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA identity_integration TO svc_identity_integration;
