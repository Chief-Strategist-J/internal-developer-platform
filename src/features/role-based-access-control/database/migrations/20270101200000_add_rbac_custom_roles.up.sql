-- migration:      20270101200000
-- description:    let a tenant keep its own roles beside the built-in ones
-- author:         platform-core
-- date:           2027-01-01T20:00:00Z
-- reversible:     YES
-- lock_impact:    LOW
-- replica_impact: NONE
-- compatibility:  BACKWARD_COMPATIBLE
-- contract_rev:   2.0
-- lock_timeout:   3s
-- statement_timeout: 10s

SET lock_timeout = '3s';
SET statement_timeout = '10s';

ALTER TABLE role_based_access_control.rbac_roles
    ADD COLUMN IF NOT EXISTS tenant_id VARCHAR(128),
    ADD COLUMN IF NOT EXISTS display_name VARCHAR(64),
    ADD COLUMN IF NOT EXISTS description VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS version BIGINT NOT NULL DEFAULT 1;
ALTER TABLE role_based_access_control.rbac_roles
    DROP CONSTRAINT IF EXISTS rbac_roles_custom_ck,
    ADD CONSTRAINT rbac_roles_custom_ck CHECK ((tenant_id IS NULL AND display_name IS NULL) OR (tenant_id <> '' AND btrim(display_name) <> ''));
CREATE UNIQUE INDEX IF NOT EXISTS rbac_roles_tenant_display_uq
    ON role_based_access_control.rbac_roles (tenant_id, lower(display_name));

ALTER TABLE role_based_access_control.rbac_roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.rbac_roles FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rbac_roles_builtin_read ON role_based_access_control.rbac_roles;
CREATE POLICY rbac_roles_builtin_read ON role_based_access_control.rbac_roles
    FOR SELECT USING (tenant_id IS NULL);
DROP POLICY IF EXISTS rbac_roles_tenant_isolation ON role_based_access_control.rbac_roles;
CREATE POLICY rbac_roles_tenant_isolation ON role_based_access_control.rbac_roles
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''))
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), ''));
