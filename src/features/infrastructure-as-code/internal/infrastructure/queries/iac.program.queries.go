/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM SQL QUERIES (V.3 role 10, SQL-0)

 1. Role:
    - Holds all SQL statements for the Terraform/cloud-program entity tables in infrastructure_as_code.
 2. Invariants:
    - Zero inline SQL outside queries package (SQL-0); zero inline comments below header.
*/
package queries

const (
	InsertProgramOutboxSQL = `
		INSERT INTO infrastructure_as_code.outbox (tenant_id, id, aggregate_id, event_type, payload, occurred_at, trace_context)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7)
		ON CONFLICT (tenant_id, id) DO NOTHING`

	InsertCloudConnSQL = `
		INSERT INTO infrastructure_as_code.cloud_connections (
			tenant_id, id, name, provider, auth_type, status, account_id, role_arn, external_id_ref,
			gcp_project_id, service_account, credential_ref, default_region, allowed_regions_json,
			identity_json, version, created_at, updated_at,
			azure_tenant_id, azure_client_id, azure_subscription_id, base_url, health_path, allowed_private_cidr,
			created_by, changed_by, approved_by, approved_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14::jsonb,NULLIF($15,'null')::jsonb,$16,$17,$18,NULLIF($19,''),NULLIF($20,''),NULLIF($21,''),NULLIF($22,''),NULLIF($23,''),NULLIF($24,'')::cidr,NULLIF($25,''),NULLIF($26,''),NULLIF($27,''),$28)`

	SelectCloudConnSQL = `
		SELECT tenant_id, id, name, provider, auth_type, status, account_id, role_arn, external_id_ref,
		       gcp_project_id, service_account, credential_ref, default_region, allowed_regions_json,
		       identity_json, version, created_at, updated_at,
		       COALESCE(azure_tenant_id, ''), COALESCE(azure_client_id, ''), COALESCE(azure_subscription_id, ''),
		       COALESCE(base_url, ''), COALESCE(health_path, ''), COALESCE(allowed_private_cidr::text, ''),
		       COALESCE(created_by, ''), COALESCE(changed_by, ''), COALESCE(approved_by, ''), approved_at
		FROM infrastructure_as_code.cloud_connections
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListCloudConnsSQL = `
		SELECT tenant_id, id, name, provider, auth_type, status, account_id, role_arn, external_id_ref,
		       gcp_project_id, service_account, credential_ref, default_region, allowed_regions_json,
		       identity_json, version, created_at, updated_at,
		       COALESCE(azure_tenant_id, ''), COALESCE(azure_client_id, ''), COALESCE(azure_subscription_id, ''),
		       COALESCE(base_url, ''), COALESCE(health_path, ''), COALESCE(allowed_private_cidr::text, ''),
		       COALESCE(created_by, ''), COALESCE(changed_by, ''), COALESCE(approved_by, ''), approved_at
		FROM infrastructure_as_code.cloud_connections
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC LIMIT $3`

	UpdateCloudConnSQL = `
		UPDATE infrastructure_as_code.cloud_connections
		SET name = $4, default_region = $5, allowed_regions_json = $6::jsonb,
		    role_arn = $7, external_id_ref = $8, service_account = $9, credential_ref = $10,
		    status = $11, identity_json = NULLIF($12,'null')::jsonb, version = version + 1, updated_at = $13,
		    azure_tenant_id = NULLIF($14,''), azure_client_id = NULLIF($15,''), azure_subscription_id = NULLIF($16,''),
		    base_url = NULLIF($17,''), health_path = NULLIF($18,''), allowed_private_cidr = NULLIF($19,'')::cidr,
		    changed_by = NULLIF($20,''), approved_by = NULLIF($21,''), approved_at = $22
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	ListModulesSQL = `
		SELECT tenant_id, id, name, provider, kind, source, description, status, latest_version, created_at, updated_at
		FROM infrastructure_as_code.terraform_modules
		WHERE tenant_id = $1 AND ($2 = '' OR provider = $2) AND ($3 = '' OR id > $3)
		ORDER BY id ASC LIMIT $4`

	SelectModuleSQL = `
		SELECT tenant_id, id, name, provider, kind, source, description, status, latest_version, created_at, updated_at
		FROM infrastructure_as_code.terraform_modules
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	InsertTemplateSQL = `
		INSERT INTO infrastructure_as_code.infrastructure_templates (
			tenant_id, id, tenant_scope, name, display_name, description, provider, kind, module_id,
			default_version, latest_version, status, labels_json, inputs_json, outputs_json,
			terraform_req_ver, provider_reqs_json, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15::jsonb,$16,$17::jsonb,$18,$19,$20)`

	SelectTemplateSQL = `
		SELECT tenant_id, id, tenant_scope, name, display_name, description, provider, kind, module_id,
		       status, default_version, latest_version, labels_json, version, created_at, updated_at
		FROM infrastructure_as_code.infrastructure_templates
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListTemplatesSQL = `
		SELECT tenant_id, id, tenant_scope, name, display_name, description, provider, kind, module_id,
		       status, default_version, latest_version, labels_json, version, created_at, updated_at
		FROM infrastructure_as_code.infrastructure_templates
		WHERE tenant_id = $1 AND ($2 = '' OR id > $2)
		ORDER BY id ASC LIMIT $3`

	UpdateTemplateSQL = `
		UPDATE infrastructure_as_code.infrastructure_templates
		SET display_name = $4, description = $5, status = $6, default_version = $7, labels_json = $8::jsonb, version = version + 1, updated_at = $9
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	InsertInfraProjectSQL = `
		INSERT INTO infrastructure_as_code.infrastructure_projects (
			tenant_id, id, name, slug, description, owner_team, cost_center, status, labels_json, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12)`

	SelectInfraProjectSQL = `
		SELECT tenant_id, id, name, slug, description, owner_team, cost_center, status, labels_json, version, created_at, updated_at, archived_at
		FROM infrastructure_as_code.infrastructure_projects
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListInfraProjectsSQL = `
		SELECT tenant_id, id, name, slug, description, owner_team, cost_center, status, labels_json, version, created_at, updated_at, archived_at
		FROM infrastructure_as_code.infrastructure_projects
		WHERE tenant_id = $1 AND ($2 = '' OR status = $2) AND ($3 = '' OR id > $3)
		ORDER BY id ASC LIMIT $4`

	UpdateInfraProjectSQL = `
		UPDATE infrastructure_as_code.infrastructure_projects
		SET name = $4, description = $5, owner_team = $6, cost_center = $7, status = $8, labels_json = $9::jsonb,
		    archived_at = $10, version = version + 1, updated_at = $11
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	InsertInfraEnvSQL = `
		INSERT INTO infrastructure_as_code.infrastructure_environments (
			tenant_id, id, project_id, name, tier, connection_id, default_region, approvals_required, em_uid, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`

	SelectInfraEnvSQL = `
		SELECT tenant_id, id, project_id, name, tier, connection_id, default_region, approvals_required, em_uid, version, created_at, updated_at
		FROM infrastructure_as_code.infrastructure_environments
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListInfraEnvsSQL = `
		SELECT tenant_id, id, project_id, name, tier, connection_id, default_region, approvals_required, em_uid, version, created_at, updated_at
		FROM infrastructure_as_code.infrastructure_environments
		WHERE tenant_id = $1 AND project_id = $2 AND ($3 = '' OR id > $3)
		ORDER BY id ASC LIMIT $4`

	InsertTFWorkspaceSQL = `
		INSERT INTO infrastructure_as_code.terraform_workspaces (
			tenant_id, id, project_id, environment_id, name, template_id, template_version,
			repository_id, repo_ref, working_dir, connection_id, provider, region, status,
			config_version_id, state_version, reconcile_required, drift_detection_json,
			terraform_version, labels_json, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18::jsonb,$19,$20::jsonb,$21,$22,$23)`

	SelectTFWorkspaceSQL = `
		SELECT tenant_id, id, project_id, environment_id, name, template_id, template_version,
		       repository_id, repo_ref, working_dir, connection_id, provider, region, status,
		       active_run_id, config_version_id, state_version, current_plan_id, reconcile_required,
		       drift_detection_json, terraform_version, labels_json, version, created_at, updated_at, archived_at
		FROM infrastructure_as_code.terraform_workspaces
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListTFWorkspacesSQL = `
		SELECT tenant_id, id, project_id, environment_id, name, template_id, template_version,
		       repository_id, repo_ref, working_dir, connection_id, provider, region, status,
		       active_run_id, config_version_id, state_version, current_plan_id, reconcile_required,
		       drift_detection_json, terraform_version, labels_json, version, created_at, updated_at, archived_at
		FROM infrastructure_as_code.terraform_workspaces
		WHERE tenant_id = $1 AND ($2 = '' OR project_id = $2) AND ($3 = '' OR environment_id = $3) AND ($4 = '' OR id > $4)
		ORDER BY id ASC LIMIT $5`

	UpdateTFWorkspaceSQL = `
		UPDATE infrastructure_as_code.terraform_workspaces
		SET template_version = $4, repository_id = $5, repo_ref = $6, working_dir = $7, status = $8,
		    active_run_id = $9, config_version_id = $10, current_plan_id = $11, reconcile_required = $12,
		    drift_detection_json = $13::jsonb, labels_json = $14::jsonb, archived_at = $15,
		    version = version + 1, updated_at = $16
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	SelectWorkspaceVarsSQL = `
		SELECT tenant_id, var_key, value_type, sensitive, COALESCE(plain_value,''), secret_ref, description, updated_at, updated_by
		FROM infrastructure_as_code.workspace_variables
		WHERE tenant_id = $1 AND workspace_id = $2
		ORDER BY var_key ASC, workspace_id`

	DeleteWorkspaceVarsSQL = `
		DELETE FROM infrastructure_as_code.workspace_variables
		WHERE tenant_id = $1 AND workspace_id = $2`

	DeleteSingleWorkspaceVarSQL = `
		DELETE FROM infrastructure_as_code.workspace_variables
		WHERE tenant_id = $1 AND workspace_id = $2 AND var_key = $3`

	InsertWorkspaceVarSQL = `
		INSERT INTO infrastructure_as_code.workspace_variables (
			tenant_id, workspace_id, var_key, value_type, sensitive, plain_value, secret_ref, description, updated_at, updated_by
		) VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),$7,$8,$9,$10)`

	InsertTFPlanSQL = `
		INSERT INTO infrastructure_as_code.terraform_plans (
			tenant_id, id, run_id, workspace_id, project_id, kind, operation, status,
			summary_json, changes_json, approval_required, approval_json, policy_check_json,
			bindings_json, destructive, cost_estimate_json, expires_at, requested_by, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10::jsonb,$11,$12::jsonb,$13::jsonb,$14::jsonb,$15,NULLIF($16,'null')::jsonb,$17,$18,$19,$20,$21)`

	SelectTFPlanSQL = `
		SELECT tenant_id, id, run_id, workspace_id, project_id, kind, operation, status,
		       summary_json, changes_json, approval_required, approval_json, policy_check_json,
		       bindings_json, destructive, cost_estimate_json, expires_at, superseded_by_plan_id,
		       applied_run_id, requested_by, version, created_at, updated_at
		FROM infrastructure_as_code.terraform_plans
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	UpdateTFPlanSQL = `
		UPDATE infrastructure_as_code.terraform_plans
		SET status = $4, approval_json = $5::jsonb, policy_check_json = $6::jsonb,
		    applied_run_id = $7, version = version + 1, updated_at = $8
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	InsertProgRunSQL = `
		INSERT INTO infrastructure_as_code.terraform_program_runs (
			tenant_id, id, workspace_id, project_id, run_type, status, plan_id, config_version_id,
			trigger_source, initiated_by, attempt, retry_of_run_id, queued_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`

	SelectProgRunSQL = `
		SELECT tenant_id, id, workspace_id, project_id, run_type, status, plan_id, config_version_id,
		       state_version_before, state_version_after, trigger_source, initiated_by, attempt,
		       retry_of_run_id, failure_json, applied_count, failed_count, queued_at, started_at, finished_at, cancel_requested_at, version
		FROM infrastructure_as_code.terraform_program_runs
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListProjectRunsSQL = `
		SELECT tenant_id, id, workspace_id, project_id, run_type, status, plan_id, config_version_id,
		       state_version_before, state_version_after, trigger_source, initiated_by, attempt,
		       retry_of_run_id, failure_json, applied_count, failed_count, queued_at, started_at, finished_at, cancel_requested_at, version
		FROM infrastructure_as_code.terraform_program_runs
		WHERE tenant_id = $1 AND project_id = $2
		ORDER BY queued_at DESC, id LIMIT 200`

	UpdateProgRunSQL = `
		UPDATE infrastructure_as_code.terraform_program_runs
		SET status = $3, cancel_requested_at = $4, finished_at = $5, version = version + 1
		WHERE tenant_id = $1 AND id = $2
  AND status NOT IN ('SUCCEEDED', 'PARTIAL', 'FAILED', 'BLOCKED', 'CANCELLED')`

	InsertDriftReportSQL = `
		INSERT INTO infrastructure_as_code.drift_reports (
			tenant_id, id, workspace_id, project_id, run_id, status, detected_at, drifted_count, items_json, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10)`

	SelectDriftReportSQL = `
		SELECT tenant_id, id, workspace_id, project_id, run_id, status, detected_at, drifted_count, items_json, reconcile_plan_id, reconciled_at, version
		FROM infrastructure_as_code.drift_reports
		WHERE tenant_id = $1 AND id = $2 LIMIT 1`

	ListDriftReportsSQL = `
		SELECT tenant_id, id, workspace_id, project_id, run_id, status, detected_at, drifted_count, items_json, reconcile_plan_id, reconciled_at, version
		FROM infrastructure_as_code.drift_reports
		WHERE tenant_id = $1 AND ($2 = '' OR workspace_id = $2) AND ($3 = '' OR id > $3)
		ORDER BY id ASC LIMIT $4`

	InsertInfraTargetSQL = `
		INSERT INTO infrastructure_as_code.infrastructure_targets (
			tenant_id, id, app_id, environment_id, project_id, provider, target_type, resource_id, cluster_id, namespace, is_default, created_by, version, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`

	SelectInfraTargetSQL = `
		SELECT tenant_id, id, app_id, environment_id, project_id, provider, target_type, resource_id, cluster_id, namespace, is_default, created_by, version, created_at
		FROM infrastructure_as_code.infrastructure_targets
		WHERE tenant_id = $1 AND app_id = $2 AND id = $3 LIMIT 1`

	ListInfraTargetsSQL = `
		SELECT tenant_id, id, app_id, environment_id, project_id, provider, target_type, resource_id, cluster_id, namespace, is_default, created_by, version, created_at
		FROM infrastructure_as_code.infrastructure_targets
		WHERE tenant_id = $1 AND app_id = $2 AND ($3 = '' OR id > $3)
		ORDER BY id ASC LIMIT $4`

	DeleteInfraTargetSQL = `
		DELETE FROM infrastructure_as_code.infrastructure_targets
		WHERE tenant_id = $1 AND app_id = $2 AND id = $3 AND version = $4`
)
