-- migration:      20261212110200
-- description:    create secrets and secret_versions with envelope ciphertext columns, immutability and state guard triggers, RLS
-- author:         platform-core
-- date:           2026-12-12T11:02:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | TRIGGER | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.secrets (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    path VARCHAR(255) NOT NULL,
    secret_type VARCHAR(16) NOT NULL,
    state VARCHAR(16) NOT NULL,
    current_version INTEGER NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    CONSTRAINT secrets_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT secrets_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT secrets_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT secrets_path_ck CHECK (path <> '' AND path = btrim(path) AND path = lower(path)),
    CONSTRAINT secrets_type_ck CHECK (secret_type IN ('static')),
    CONSTRAINT secrets_state_ck CHECK (state IN ('active', 'revoked')),
    CONSTRAINT secrets_current_version_ck CHECK (current_version >= 1),
    CONSTRAINT secrets_revoked_ck CHECK ((state = 'revoked') = (revoked_at IS NOT NULL)),
    CONSTRAINT secrets_tenant_path_uk UNIQUE (tenant_id, path)
);

CREATE TABLE IF NOT EXISTS secrets_management.secret_versions (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    secret_id VARCHAR(128) NOT NULL,
    version INTEGER NOT NULL,
    state VARCHAR(16) NOT NULL,
    algorithm VARCHAR(64) NOT NULL,
    key_uri TEXT NOT NULL,
    encrypted_dek BYTEA NOT NULL,
    nonce BYTEA NOT NULL,
    ciphertext BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    CONSTRAINT secret_versions_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT secret_versions_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT secret_versions_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT secret_versions_version_ck CHECK (version >= 1),
    CONSTRAINT secret_versions_state_ck CHECK (state IN ('committed', 'active', 'deprecated', 'revoked')),
    CONSTRAINT secret_versions_algorithm_ck CHECK (algorithm <> '' AND algorithm = btrim(algorithm)),
    CONSTRAINT secret_versions_key_uri_ck CHECK (key_uri <> '' AND key_uri = btrim(key_uri)),
    CONSTRAINT secret_versions_dek_ck CHECK (octet_length(encrypted_dek) > 0),
    CONSTRAINT secret_versions_nonce_ck CHECK (octet_length(nonce) = 12),
    CONSTRAINT secret_versions_ciphertext_ck CHECK (octet_length(ciphertext) >= 16),
    CONSTRAINT secret_versions_revoked_ck CHECK ((state = 'revoked') = (revoked_at IS NOT NULL)),
    CONSTRAINT secret_versions_secret_version_uk UNIQUE (tenant_id, secret_id, version),
    CONSTRAINT secret_versions_secret_fk FOREIGN KEY (tenant_id, secret_id) REFERENCES secrets_management.secrets (tenant_id, id)
);

CREATE UNIQUE INDEX IF NOT EXISTS secret_versions_one_active_uk
    ON secrets_management.secret_versions (tenant_id, secret_id)
    WHERE state = 'active';

CREATE OR REPLACE FUNCTION secrets_management.secrets_guard_update()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF OLD.state = 'revoked'
       OR NEW.current_version < OLD.current_version
       OR (to_jsonb(NEW) - 'state' - 'current_version' - 'updated_at' - 'revoked_at')
          IS DISTINCT FROM (to_jsonb(OLD) - 'state' - 'current_version' - 'updated_at' - 'revoked_at') THEN
        RAISE EXCEPTION 'secrets_management: secrets allow only forward state and version updates'
            USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS secrets_guard_update ON secrets_management.secrets;
CREATE TRIGGER secrets_guard_update
    BEFORE UPDATE ON secrets_management.secrets
    FOR EACH ROW EXECUTE FUNCTION secrets_management.secrets_guard_update();

CREATE OR REPLACE FUNCTION secrets_management.secret_versions_immutable()
RETURNS trigger
LANGUAGE plpgsql
AS $fn$
BEGIN
    IF (to_jsonb(NEW) - 'state' - 'revoked_at') IS DISTINCT FROM (to_jsonb(OLD) - 'state' - 'revoked_at') THEN
        RAISE EXCEPTION 'secrets_management: secret_versions envelope and identity columns are immutable'
            USING ERRCODE = 'P0001';
    END IF;
    IF NOT (
        (OLD.state = 'committed' AND NEW.state IN ('active', 'revoked'))
        OR (OLD.state = 'active' AND NEW.state IN ('deprecated', 'revoked'))
        OR (OLD.state = 'deprecated' AND NEW.state = 'revoked')
    ) THEN
        RAISE EXCEPTION 'secrets_management: illegal secret version transition % -> %', OLD.state, NEW.state
            USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$fn$;

DROP TRIGGER IF EXISTS secret_versions_immutable_trg ON secrets_management.secret_versions;
CREATE TRIGGER secret_versions_immutable_trg
    BEFORE UPDATE ON secrets_management.secret_versions
    FOR EACH ROW EXECUTE FUNCTION secrets_management.secret_versions_immutable();

DROP TRIGGER IF EXISTS secret_versions_no_delete ON secrets_management.secret_versions;
CREATE TRIGGER secret_versions_no_delete
    BEFORE DELETE ON secrets_management.secret_versions
    FOR EACH ROW EXECUTE FUNCTION secrets_management.reject_mutation();

DROP TRIGGER IF EXISTS secret_versions_no_truncate ON secrets_management.secret_versions;
CREATE TRIGGER secret_versions_no_truncate
    BEFORE TRUNCATE ON secrets_management.secret_versions
    FOR EACH STATEMENT EXECUTE FUNCTION secrets_management.reject_mutation();

DROP TRIGGER IF EXISTS secrets_no_delete ON secrets_management.secrets;
CREATE TRIGGER secrets_no_delete
    BEFORE DELETE ON secrets_management.secrets
    FOR EACH ROW EXECUTE FUNCTION secrets_management.reject_mutation();

DROP TRIGGER IF EXISTS secrets_no_truncate ON secrets_management.secrets;
CREATE TRIGGER secrets_no_truncate
    BEFORE TRUNCATE ON secrets_management.secrets
    FOR EACH STATEMENT EXECUTE FUNCTION secrets_management.reject_mutation();

ALTER TABLE secrets_management.secrets ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.secrets FORCE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.secret_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.secret_versions FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS secrets_select_isolation ON secrets_management.secrets;
CREATE POLICY secrets_select_isolation ON secrets_management.secrets
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secrets_insert_isolation ON secrets_management.secrets;
CREATE POLICY secrets_insert_isolation ON secrets_management.secrets
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secrets_update_isolation ON secrets_management.secrets;
CREATE POLICY secrets_update_isolation ON secrets_management.secrets
    FOR UPDATE TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secret_versions_select_isolation ON secrets_management.secret_versions;
CREATE POLICY secret_versions_select_isolation ON secrets_management.secret_versions
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secret_versions_insert_isolation ON secrets_management.secret_versions;
CREATE POLICY secret_versions_insert_isolation ON secrets_management.secret_versions
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS secret_versions_update_isolation ON secrets_management.secret_versions;
CREATE POLICY secret_versions_update_isolation ON secrets_management.secret_versions
    FOR UPDATE TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON secrets_management.secrets FROM PUBLIC;
REVOKE ALL ON secrets_management.secret_versions FROM PUBLIC;
GRANT SELECT, INSERT ON secrets_management.secrets TO svc_secrets_management;
GRANT UPDATE (state, current_version, updated_at, revoked_at) ON secrets_management.secrets TO svc_secrets_management;
GRANT SELECT, INSERT ON secrets_management.secret_versions TO svc_secrets_management;
GRANT UPDATE (state, revoked_at) ON secrets_management.secret_versions TO svc_secrets_management;
