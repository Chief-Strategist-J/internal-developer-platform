SET lock_timeout = '3s';
SET statement_timeout = '10s';

-- Refuses to run while a custom role still has holders (role_name FK is ON DELETE RESTRICT).
ALTER TABLE role_based_access_control.rbac_roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE role_based_access_control.rbac_roles DISABLE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS rbac_roles_builtin_read ON role_based_access_control.rbac_roles;
DROP POLICY IF EXISTS rbac_roles_tenant_isolation ON role_based_access_control.rbac_roles;
DELETE FROM role_based_access_control.rbac_roles WHERE tenant_id IS NOT NULL;
DROP INDEX IF EXISTS role_based_access_control.rbac_roles_tenant_display_uq;
ALTER TABLE role_based_access_control.rbac_roles
    DROP CONSTRAINT IF EXISTS rbac_roles_custom_ck,
    DROP COLUMN IF EXISTS tenant_id,
    DROP COLUMN IF EXISTS display_name,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS version;
