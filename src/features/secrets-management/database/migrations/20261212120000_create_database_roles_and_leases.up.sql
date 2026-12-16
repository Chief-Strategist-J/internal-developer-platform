-- migration:      20261212120000
-- description:    create database_roles and leases for dynamic database credentials with state guard, RLS and sweeper read access
-- author:         platform-core
-- date:           2026-12-12T12:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for new tables only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | TRIGGER | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.database_roles (
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    name VARCHAR(63) NOT NULL,
    engine VARCHAR(16) NOT NULL,
    connection_path VARCHAR(255) NOT NULL,
    grant_roles TEXT[] NOT NULL,
    default_ttl_seconds INTEGER NOT NULL,
    max_ttl_seconds INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT database_roles_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT database_roles_public_id_uk UNIQUE (public_id),
    CONSTRAINT database_roles_tenant_name_uk UNIQUE (tenant_id, name),
    CONSTRAINT database_roles_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT database_roles_id_ck CHECK (id <> '' AND public_id <> ''),
    CONSTRAINT database_roles_name_ck CHECK (name ~ '^[a-z0-9][a-z0-9_-]{0,62}$'),
    CONSTRAINT database_roles_engine_ck CHECK (engine IN ('postgres')),
    CONSTRAINT database_roles_grants_ck CHECK (cardinality(grant_roles) >= 1),
    CONSTRAINT database_roles_ttl_ck CHECK (default_ttl_seconds > 0 AND max_ttl_seconds >= default_ttl_seconds AND max_ttl_seconds <= 86400),
    CONSTRAINT database_roles_secret_fk FOREIGN KEY (tenant_id, connection_path) REFERENCES secrets_management.secrets (tenant_id, path)
);

CREATE TABLE IF NOT EXISTS secrets_management.leases (
    id VARCHAR(128) NOT NULL,
    public_id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    role_name VARCHAR(63) NOT NULL,
    connection_path VARCHAR(255) NOT NULL,
    username VARCHAR(63) NOT NULL,
    target VARCHAR(512) NOT NULL,
    state VARCHAR(16) NOT NULL,
    reason VARCHAR(32) NOT NULL,
    request_key VARCHAR(255) NOT NULL,
    issued_by VARCHAR(255) NOT NULL,
    last_error_code VARCHAR(64) NOT NULL,
    version INTEGER NOT NULL,
    attempts INTEGER NOT NULL,
    ttl_seconds INTEGER NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    max_expires_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    CONSTRAINT leases_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT leases_public_id_uk UNIQUE (public_id),
    CONSTRAINT leases_username_uk UNIQUE (username),
    CONSTRAINT leases_request_uk UNIQUE (tenant_id, issued_by, request_key),
    CONSTRAINT leases_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT leases_id_ck CHECK (id <> '' AND public_id <> ''),
    CONSTRAINT leases_username_ck CHECK (username ~ '^idp_l_[0-9a-f]{32}$'),
    CONSTRAINT leases_state_ck CHECK (state IN ('issuing', 'active', 'revoking', 'revoked', 'orphaned')),
    CONSTRAINT leases_version_ck CHECK (version >= 1 AND attempts >= 0 AND ttl_seconds > 0),
    CONSTRAINT leases_expiry_ck CHECK (expires_at <= max_expires_at AND max_expires_at <= issued_at + INTERVAL '24 hours'),
    CONSTRAINT leases_due_ck CHECK ((due_at IS NULL) = (state IN ('revoked', 'orphaned'))),
    CONSTRAINT leases_revoked_ck CHECK ((state = 'revoked') = (revoked_at IS NOT NULL)),
    CONSTRAINT leases_role_fk FOREIGN KEY (tenant_id, role_name) REFERENCES secrets_management.database_roles (tenant_id, name)
);

CREATE INDEX IF NOT EXISTS idx_database_roles_connection
    ON secrets_management.database_roles (tenant_id, connection_path);

CREATE INDEX IF NOT EXISTS idx_leases_role
    ON secrets_management.leases (tenant_id, role_name);

CREATE INDEX IF NOT EXISTS idx_leases_due
    ON secrets_management.leases (due_at)
    WHERE due_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_leases_connection
    ON secrets_management.leases (tenant_id, connection_path)
    WHERE state <> 'revoked';

CREATE OR REPLACE FUNCTION secrets_management.leases_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF NEW.version <= OLD.version
       OR (to_jsonb(NEW) - '{state,reason,last_error_code,version,attempts,expires_at,due_at,revoked_at}'::text[])
          IS DISTINCT FROM (to_jsonb(OLD) - '{state,reason,last_error_code,version,attempts,expires_at,due_at,revoked_at}'::text[]) THEN
        RAISE EXCEPTION 'secrets_management: lease identity is immutable and its version only grows'
            USING ERRCODE = 'P0001';
    END IF;
    IF OLD.state = 'revoked' OR NOT (
        NEW.state = OLD.state
        OR (OLD.state = 'issuing' AND NEW.state IN ('active', 'revoking'))
        OR (OLD.state = 'active' AND NEW.state = 'revoking')
        OR (OLD.state = 'revoking' AND NEW.state IN ('revoked', 'orphaned'))
        OR (OLD.state = 'orphaned' AND NEW.state = 'revoking')
    ) THEN
        RAISE EXCEPTION 'secrets_management: illegal lease transition % -> %', OLD.state, NEW.state
            USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS leases_guard_update ON secrets_management.leases;
CREATE TRIGGER leases_guard_update
    BEFORE UPDATE ON secrets_management.leases
    FOR EACH ROW EXECUTE FUNCTION secrets_management.leases_guard_update();

DROP TRIGGER IF EXISTS leases_no_delete ON secrets_management.leases;
CREATE TRIGGER leases_no_delete
    BEFORE DELETE ON secrets_management.leases
    FOR EACH ROW EXECUTE FUNCTION secrets_management.reject_mutation();

DROP TRIGGER IF EXISTS leases_no_truncate ON secrets_management.leases;
CREATE TRIGGER leases_no_truncate
    BEFORE TRUNCATE ON secrets_management.leases
    FOR EACH STATEMENT EXECUTE FUNCTION secrets_management.reject_mutation();

DROP TRIGGER IF EXISTS database_roles_no_delete ON secrets_management.database_roles;
CREATE TRIGGER database_roles_no_delete
    BEFORE DELETE ON secrets_management.database_roles
    FOR EACH ROW EXECUTE FUNCTION secrets_management.reject_mutation();

ALTER TABLE secrets_management.database_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.database_roles FORCE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.leases ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.leases FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS database_roles_select_isolation ON secrets_management.database_roles;
CREATE POLICY database_roles_select_isolation ON secrets_management.database_roles
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS database_roles_insert_isolation ON secrets_management.database_roles;
CREATE POLICY database_roles_insert_isolation ON secrets_management.database_roles
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS leases_select_isolation ON secrets_management.leases;
CREATE POLICY leases_select_isolation ON secrets_management.leases
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS leases_insert_isolation ON secrets_management.leases;
CREATE POLICY leases_insert_isolation ON secrets_management.leases
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS leases_update_isolation ON secrets_management.leases;
CREATE POLICY leases_update_isolation ON secrets_management.leases
    FOR UPDATE TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS leases_sweeper_select ON secrets_management.leases;
CREATE POLICY leases_sweeper_select ON secrets_management.leases
    FOR SELECT TO svc_secrets_management_relay
    USING (due_at IS NOT NULL);

REVOKE ALL ON secrets_management.database_roles FROM PUBLIC;
REVOKE ALL ON secrets_management.leases FROM PUBLIC;
GRANT SELECT, INSERT ON secrets_management.database_roles TO svc_secrets_management;
GRANT SELECT, INSERT ON secrets_management.leases TO svc_secrets_management;
GRANT UPDATE (state, reason, last_error_code, version, attempts, expires_at, due_at, revoked_at) ON secrets_management.leases TO svc_secrets_management;
GRANT SELECT (tenant_id, public_id, due_at) ON secrets_management.leases TO svc_secrets_management_relay;
