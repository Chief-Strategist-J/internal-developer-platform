package rbac

type RoleRecord struct {
	Name        RoleName     `json:"name"`
	DisplayName string       `json:"displayName"`
	Description string       `json:"description"`
	BuiltIn     bool         `json:"builtIn"`
	Version     int64        `json:"version"`
	Permissions []Permission `json:"permissions"`
	Holders     []string     `json:"holders"`
}

type PermissionEntry struct {
	Resource  Resource `json:"resource"`
	Action    Action   `json:"action"`
	Area      string   `json:"area"`
	Label     string   `json:"label"`
	Sensitive bool     `json:"sensitive"`
	Grantable bool     `json:"grantable"`
}

type RoleMatrix struct {
	Roles       []RoleRecord      `json:"roles"`
	Permissions []PermissionEntry `json:"permissions"`
}

type SaveRoleRequest struct {
	DisplayName string       `json:"displayName"`
	Description string       `json:"description"`
	Permissions []Permission `json:"permissions"`
}
