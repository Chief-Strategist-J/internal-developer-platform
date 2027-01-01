package queries

const (
	FlowListRoles = `
		SELECT name, permissions, COALESCE(display_name, name), description, tenant_id IS NULL, version
		FROM role_based_access_control.rbac_roles
		WHERE tenant_id IS NULL OR tenant_id = $1
		ORDER BY tenant_id IS NOT NULL, created_at, name;
	`

	FlowListRoleHolders = `
		SELECT role_name, subject_id
		FROM role_based_access_control.rbac_user_bindings
		WHERE tenant_id = $1 AND subject_id <> ''
		ORDER BY role_name, subject_id;
	`

	FlowInsertRole = `
		INSERT INTO role_based_access_control.rbac_roles (name, tenant_id, display_name, description, permissions)
		VALUES ($1, $2, $3, $4, $5);
	`

	FlowUpdateRole = `
		UPDATE role_based_access_control.rbac_roles
		SET display_name = $3, description = $4, permissions = $5, version = version + 1
		WHERE name = $1 AND tenant_id = $2 AND version = $6;
	`

	FlowDeleteRole = `
		DELETE FROM role_based_access_control.rbac_roles
		WHERE name = $1 AND tenant_id = $2 AND version = $3;
	`

	FlowBoundCustomPermissions = `
		SELECT r.name, r.permissions
		FROM role_based_access_control.rbac_user_bindings b
		JOIN role_based_access_control.rbac_roles r ON r.name = b.role_name AND r.tenant_id = b.tenant_id
		WHERE b.tenant_id = $1 AND b.subject_id = $2;
	`
)
