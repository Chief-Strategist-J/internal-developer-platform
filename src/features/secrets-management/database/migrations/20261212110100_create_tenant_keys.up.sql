-- migration:      20261212110100
-- description:    create tenant_keys: one active KEK reference per tenant with RLS
-- author:         platform-core
-- date:           2026-12-12T11:01:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema objects only; no existing reader affected)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | INDEX | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.tenant_keys (
    id VARCHAR(128) NOT NULL,
    tenant_id VARCHAR(128) NOT NULL,
    key_uri TEXT NOT NULL,
    state VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT tenant_keys_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT tenant_keys_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT tenant_keys_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT tenant_keys_key_uri_ck CHECK (key_uri <> '' AND key_uri = btrim(key_uri)),
    CONSTRAINT tenant_keys_state_ck CHECK (state IN ('active', 'disabled')),
    CONSTRAINT tenant_keys_tenant_key_uri_uk UNIQUE (tenant_id, key_uri)
);

CREATE UNIQUE INDEX IF NOT EXISTS tenant_keys_one_active_uk
    ON secrets_management.tenant_keys (tenant_id)
    WHERE state = 'active';

ALTER TABLE secrets_management.tenant_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.tenant_keys FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_keys_select_isolation ON secrets_management.tenant_keys;
CREATE POLICY tenant_keys_select_isolation ON secrets_management.tenant_keys
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true));

DROP POLICY IF EXISTS tenant_keys_insert_isolation ON secrets_management.tenant_keys;
CREATE POLICY tenant_keys_insert_isolation ON secrets_management.tenant_keys
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON secrets_management.tenant_keys FROM PUBLIC;
GRANT SELECT, INSERT ON secrets_management.tenant_keys TO svc_secrets_management;
