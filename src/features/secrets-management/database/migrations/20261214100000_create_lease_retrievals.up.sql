-- migration:      20261214100000
-- description:    one-time password retrievals for database leases
-- author:         platform-core
-- date:           2026-12-14T10:00:00Z
-- reversible:     YES
-- lock_impact:    LOW (CREATE TABLE for a new table only)
-- replica_impact: NONE (additive DDL only)
-- compatibility:  BACKWARD_COMPATIBLE (new schema object only)
-- contract_rev:   2.0
-- lock_timeout:   3s
-- recipe:         TABLE | RLS | GRANTS

SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.lease_retrievals (
    tenant_id VARCHAR(128) NOT NULL,
    lease_public_id VARCHAR(128) NOT NULL,
    token_hash BYTEA NOT NULL,
    ciphertext BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT lease_retrievals_pk PRIMARY KEY (tenant_id, lease_public_id),
    CONSTRAINT lease_retrievals_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT lease_retrievals_hash_ck CHECK (octet_length(token_hash) = 32),
    CONSTRAINT lease_retrievals_lease_fk FOREIGN KEY (lease_public_id) REFERENCES secrets_management.leases (public_id)
);

ALTER TABLE secrets_management.lease_retrievals ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.lease_retrievals FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS lease_retrievals_isolation ON secrets_management.lease_retrievals;
CREATE POLICY lease_retrievals_isolation ON secrets_management.lease_retrievals
    FOR ALL TO svc_secrets_management
    USING (tenant_id = current_setting('app.current_tenant_id', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant_id', true));

REVOKE ALL ON secrets_management.lease_retrievals FROM PUBLIC;
GRANT SELECT, INSERT, DELETE ON secrets_management.lease_retrievals TO svc_secrets_management;
