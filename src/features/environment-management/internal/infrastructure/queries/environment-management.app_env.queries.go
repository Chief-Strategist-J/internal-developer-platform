/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APP ENVIRONMENT VARIABLES & CONFIG QUERIES (V.3 role 10, SQL-0)

 1. Role:
    - Holds all SQL statements for app_env_states and app_env_variables.
 2. Invariants:
    - Zero inline SQL outside queries package (SQL-0); zero inline comments below header.
*/
package queries

const (
	EnsureAppEnvState = `
		INSERT INTO environment_management.app_env_states (
			tenant_id, app_id, environment, revision, config_revision
		) VALUES ($1, $2, $3, 0, 0)
		ON CONFLICT (tenant_id, app_id, environment) DO NOTHING`

	SelectAppEnvStateForUpdate = `
		SELECT revision, pending_redeploy, config_revision, runtime_json,
		       requires_approval, auto_rollback_on_failure, feature_flags_json, updated_by, updated_at
		FROM environment_management.app_env_states
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3
		FOR UPDATE`

	SelectAppEnvVariables = `
		SELECT var_key, is_secret, COALESCE(plain_value,''), COALESCE(secret_ref,''),
		       masked, source, updated_by, updated_at
		FROM environment_management.app_env_variables
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3
		ORDER BY var_key ASC, app_id, environment`

	DeleteAllAppEnvVariables = `
		DELETE FROM environment_management.app_env_variables
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3`

	DeleteSingleAppEnvVariable = `
		DELETE FROM environment_management.app_env_variables
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3 AND var_key = $4`

	InsertAppEnvVariable = `
		INSERT INTO environment_management.app_env_variables (
			tenant_id, app_id, environment, var_key, is_secret, plain_value, secret_ref, masked, source, updated_by, updated_at
		) VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),$8,$9,$10,$11)`

	BumpAppEnvVarsRevision = `
		UPDATE environment_management.app_env_states
		SET revision = revision + 1, pending_redeploy = $4, updated_by = $5, updated_at = $6
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3
		RETURNING revision`

	UpdateAppEnvConfigOptimistic = `
		UPDATE environment_management.app_env_states
		SET runtime_json = NULLIF($4,'null')::jsonb,
		    requires_approval = $5,
		    auto_rollback_on_failure = $6,
		    feature_flags_json = $7::jsonb,
		    config_revision = config_revision + 1,
		    updated_by = $8,
		    updated_at = $9
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3 AND config_revision = $10
		RETURNING config_revision`
)
