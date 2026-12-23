SET lock_timeout = '3s';
SET statement_timeout = '10s';

CREATE TABLE IF NOT EXISTS secrets_management.orphan_lease_resolutions (
    tenant_id VARCHAR(128) NOT NULL,
    id VARCHAR(128) NOT NULL,
    lease_id VARCHAR(128) NOT NULL,
    lease_public_id VARCHAR(128) NOT NULL,
    username VARCHAR(63) NOT NULL,
    target VARCHAR(512) NOT NULL,
    connection_path VARCHAR(255) NOT NULL,
    role_name VARCHAR(63) NOT NULL,
    last_error_code VARCHAR(64) NOT NULL,
    attempts INTEGER NOT NULL,
    status VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    resolved_by VARCHAR(255) NOT NULL DEFAULT '',
    CONSTRAINT orphan_lease_resolutions_pk PRIMARY KEY (tenant_id, id),
    CONSTRAINT orphan_lease_resolutions_lease_uk UNIQUE (tenant_id, lease_id),
    CONSTRAINT orphan_lease_resolutions_lease_fk FOREIGN KEY (tenant_id, lease_id)
        REFERENCES secrets_management.leases (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT orphan_lease_resolutions_tenant_ck CHECK (tenant_id <> '' AND tenant_id = btrim(tenant_id)),
    CONSTRAINT orphan_lease_resolutions_id_ck CHECK (id <> '' AND id = btrim(id)),
    CONSTRAINT orphan_lease_resolutions_status_ck CHECK (status IN ('open', 'resolved')),
    CONSTRAINT orphan_lease_resolutions_resolved_ck CHECK ((status = 'resolved') = (resolved_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS idx_orphan_lease_resolutions_open
    ON secrets_management.orphan_lease_resolutions (tenant_id, created_at)
    WHERE status = 'open';

DROP TRIGGER IF EXISTS orphan_lease_resolutions_no_delete ON secrets_management.orphan_lease_resolutions;
CREATE TRIGGER orphan_lease_resolutions_no_delete
    BEFORE DELETE ON secrets_management.orphan_lease_resolutions
    FOR EACH ROW EXECUTE FUNCTION secrets_management.reject_mutation();

DROP TRIGGER IF EXISTS orphan_lease_resolutions_no_truncate ON secrets_management.orphan_lease_resolutions;
CREATE TRIGGER orphan_lease_resolutions_no_truncate
    BEFORE TRUNCATE ON secrets_management.orphan_lease_resolutions
    FOR EACH STATEMENT EXECUTE FUNCTION secrets_management.reject_mutation();

ALTER TABLE secrets_management.orphan_lease_resolutions ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets_management.orphan_lease_resolutions FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS orphan_lease_resolutions_select ON secrets_management.orphan_lease_resolutions;
CREATE POLICY orphan_lease_resolutions_select ON secrets_management.orphan_lease_resolutions
    FOR SELECT TO svc_secrets_management
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

DROP POLICY IF EXISTS orphan_lease_resolutions_insert ON secrets_management.orphan_lease_resolutions;
CREATE POLICY orphan_lease_resolutions_insert ON secrets_management.orphan_lease_resolutions
    FOR INSERT TO svc_secrets_management
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

DROP POLICY IF EXISTS orphan_lease_resolutions_update ON secrets_management.orphan_lease_resolutions;
CREATE POLICY orphan_lease_resolutions_update ON secrets_management.orphan_lease_resolutions
    FOR UPDATE TO svc_secrets_management
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));

REVOKE ALL ON secrets_management.orphan_lease_resolutions FROM PUBLIC;
GRANT SELECT, INSERT ON secrets_management.orphan_lease_resolutions TO svc_secrets_management;
GRANT UPDATE (status, resolved_at, resolved_by) ON secrets_management.orphan_lease_resolutions TO svc_secrets_management;
