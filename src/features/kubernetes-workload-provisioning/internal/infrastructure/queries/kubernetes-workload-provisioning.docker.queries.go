package queries

const (
	dockerHostColumns = `tenant_id, id, name, endpoint_type, endpoint_address, credential_ref, status, engine, labels, last_connected_at, version, created_at, updated_at`

	FLOW_SELECT_DOCKER_HOST = `
		SELECT ` + dockerHostColumns + `
		FROM kubernetes_workload_provisioning.docker_hosts
		WHERE tenant_id = $1 AND id = $2
	`

	FLOW_LIST_DOCKER_HOSTS = `
		SELECT ` + dockerHostColumns + `
		FROM kubernetes_workload_provisioning.docker_hosts
		WHERE tenant_id = $1 AND ($2 = '' OR status = $2) AND ($3 = '' OR labels ->> $3 = $4)
		ORDER BY id
		LIMIT $5
	`

	FLOW_INSERT_DOCKER_HOST = `
		INSERT INTO kubernetes_workload_provisioning.docker_hosts (
			tenant_id, id, name, endpoint_type, endpoint_address, credential_ref, status, engine, labels, last_connected_at, version, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8::jsonb, $9::jsonb, $10, $11, $12, $13)
	`

	FLOW_UPDATE_DOCKER_HOST = `
		UPDATE kubernetes_workload_provisioning.docker_hosts SET
			name = $3, endpoint_type = $4, endpoint_address = $5, credential_ref = $6::jsonb, status = $7, engine = $8::jsonb,
			labels = $9::jsonb, last_connected_at = $10, version = $11, updated_at = $12
		WHERE tenant_id = $1 AND id = $2 AND version = $13
		RETURNING ` + dockerHostColumns + `
	`

	FLOW_DELETE_DOCKER_HOST = `
		DELETE FROM kubernetes_workload_provisioning.docker_hosts
		WHERE tenant_id = $1 AND id = $2 AND version = $3
	`

	dockerSettingsColumns = `tenant_id, request_timeout_seconds, pull_timeout_seconds, default_log_tail, max_log_tail, app_id_label_key, deployment_id_label_key, version, created_at, updated_at`

	FLOW_SELECT_DOCKER_SETTINGS = `
		SELECT ` + dockerSettingsColumns + `
		FROM kubernetes_workload_provisioning.docker_settings
		WHERE tenant_id = $1
	`

	FLOW_INSERT_DOCKER_SETTINGS = `
		INSERT INTO kubernetes_workload_provisioning.docker_settings (` + dockerSettingsColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING ` + dockerSettingsColumns + `
	`

	FLOW_UPDATE_DOCKER_SETTINGS = `
		UPDATE kubernetes_workload_provisioning.docker_settings SET
			request_timeout_seconds = $2, pull_timeout_seconds = $3, default_log_tail = $4, max_log_tail = $5,
			app_id_label_key = $6, deployment_id_label_key = $7, version = $8, updated_at = $9
		WHERE tenant_id = $1 AND version = $10
		RETURNING ` + dockerSettingsColumns + `
	`

	FLOW_DELETE_DOCKER_SETTINGS = `
		DELETE FROM kubernetes_workload_provisioning.docker_settings
		WHERE tenant_id = $1 AND version = $2
	`
)
