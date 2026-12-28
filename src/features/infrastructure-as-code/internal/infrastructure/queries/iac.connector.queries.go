/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR ACCESS SQL (V.3 role 12)

 1. Role:
    - Parameterised statements for allowed hosts, token bindings, the approval queue and token usage.
*/
package queries

const (
	ListPendingApprovalsSQL = `
		SELECT tenant_id, id, name, provider, auth_type, status, account_id, role_arn,
		       gcp_project_id, service_account, credential_ref, COALESCE(azure_tenant_id, ''),
		       COALESCE(azure_client_id, ''), COALESCE(azure_subscription_id, ''), COALESCE(created_by, ''), version
		FROM infrastructure_as_code.cloud_connections
		WHERE approved_by IS NULL AND provider IN ('AWS', 'GCP', 'AZURE') AND status <> 'DISCONNECTED' AND ($1 = '' OR id > $1)
		ORDER BY id ASC LIMIT $2`

	ListAllowedHostsSQL = `SELECT host, created_by, created_at FROM infrastructure_as_code.connector_allowed_hosts ORDER BY host LIMIT $1`

	InsertAllowedHostSQL = `INSERT INTO infrastructure_as_code.connector_allowed_hosts (host, created_by, created_at) VALUES ($1, $2, $3) ON CONFLICT (host) DO NOTHING`

	DeleteAllowedHostSQL = `DELETE FROM infrastructure_as_code.connector_allowed_hosts WHERE host = $1`

	InsertTokenBindingSQL = `INSERT INTO infrastructure_as_code.connector_token_bindings (tenant_id, credential_ref, origin) VALUES ($1, $2, $3) ON CONFLICT (tenant_id, credential_ref) DO NOTHING`

	SelectTokenBindingSQL = `SELECT origin FROM infrastructure_as_code.connector_token_bindings WHERE tenant_id = $1 AND credential_ref = $2`

	CountTokenUsersSQL = `
		SELECT COUNT(*) FROM infrastructure_as_code.cloud_connections
		WHERE tenant_id = $1 AND credential_ref = $2 AND id <> $3 AND status <> 'DISCONNECTED'`
)
