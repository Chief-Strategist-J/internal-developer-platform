/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS, BUILDS & COMPOSE QUERIES (V.3 role 10, SQL-0)

 1. Role:
    - Holds all SQL statements for applications, environments, storage volumes, builds, artifacts,
    application_deployments, execution_logs, deployment_events, compose_projects, and async_operations.
 2. Invariants:
    - Zero inline SQL outside this queries package (SQL-0).
    - Zero inline comments below this header.
*/
package queries

const (
	InsertAppOutboxEvent = `
		INSERT INTO deployment_orchestrator.outbox (
			id, tenant_id, aggregate_id, event_type, schema_version, visibility, payload
		) VALUES ($1, $2, $3, $4, 'v1', 'internal', $5::jsonb)`

	InsertAsyncOperation = `
		INSERT INTO deployment_orchestrator.async_operations (
			tenant_id, id, kind, status, resource_type, resource_id, status_url, trace_id, request_id, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`

	InsertApplication = `
		INSERT INTO deployment_orchestrator.applications (
			tenant_id, id, name, display_name, description, status, source_json, owner_team, labels_json, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9::jsonb,$10,$11,$12)`

	// Application names are unique per tenant.
	SelectApplicationIDByName = `SELECT id FROM deployment_orchestrator.applications WHERE tenant_id = $1 AND name = $2`

	SelectApplicationByID = `
		SELECT tenant_id, id, name, display_name, description, status, source_json, owner_team, labels_json, version, created_at, updated_at
		FROM deployment_orchestrator.applications
		WHERE tenant_id = $1 AND id = $2
		LIMIT 1`

	ListApplicationsCursor = `
		SELECT tenant_id, id, name, display_name, description, status, source_json, owner_team, labels_json, version, created_at, updated_at
		FROM deployment_orchestrator.applications
		WHERE tenant_id = $1
		  AND ($2 = '' OR status = $2)
		  AND ($3 = '' OR owner_team = $3)
		  AND ($4 = '' OR id > $4)
		ORDER BY id ASC
		LIMIT $5`

	UpdateApplicationOptimistic = `
		UPDATE deployment_orchestrator.applications
		SET display_name = $4,
		    description = $5,
		    source_json = $6::jsonb,
		    owner_team = $7,
		    labels_json = $8::jsonb,
		    status = $9,
		    version = version + 1,
		    updated_at = $10
		WHERE tenant_id = $1 AND id = $2 AND version = $3
		RETURNING version`

	MarkApplicationDeletingOptimistic = `
		UPDATE deployment_orchestrator.applications
		SET status = 'DELETING',
		    version = version + 1,
		    updated_at = $4
		WHERE tenant_id = $1 AND id = $2 AND version = $3`

	CountRegistryReferencesInAppsAndBuilds = `
		SELECT (
			SELECT COUNT(*) FROM deployment_orchestrator.applications WHERE tenant_id = $1 AND source_json->>'registryId' = $2
		) + (
			SELECT COUNT(*) FROM deployment_orchestrator.builds WHERE tenant_id = $1 AND registry_id = $2
		)`

	InsertAppEnvironment = `
		INSERT INTO deployment_orchestrator.app_environments (
			tenant_id, app_id, name, target_json, target_type, status, current_deployment_id, requires_approval, version, created_at
		) VALUES ($1,$2,$3,$4::jsonb,$5,$6,NULLIF($7,''),$8,$9,$10)`

	SelectAppEnvironment = `
		SELECT tenant_id, app_id, name, target_json, status, COALESCE(current_deployment_id,''), requires_approval, version, created_at
		FROM deployment_orchestrator.app_environments
		WHERE tenant_id = $1 AND app_id = $2 AND name = $3
		LIMIT 1`

	ListAppEnvironmentsCursor = `
		SELECT tenant_id, app_id, name, target_json, status, COALESCE(current_deployment_id,''), requires_approval, version, created_at
		FROM deployment_orchestrator.app_environments
		WHERE tenant_id = $1 AND app_id = $2 AND ($3 = '' OR name > $3)
		ORDER BY name ASC, app_id
		LIMIT $4`

	ListAppStorageVolumes = `
		SELECT id, environment, name, volume_type, mount_path, size_bytes, created_at
		FROM deployment_orchestrator.app_storage_volumes
		WHERE tenant_id = $1 AND app_id = $2
		ORDER BY created_at DESC, id`

	InsertBuild = `
		INSERT INTO deployment_orchestrator.builds (
			tenant_id, id, app_id, status, trigger_json, source_json, dockerfile_path, context_dir,
			stages_json, image_ref_json, registry_id, scan_json, retry_of_build_id, failure_stage,
			failure_message, build_args_json, tags_json, version, created_at, started_at, completed_at
		) VALUES ($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7,$8,$9::jsonb,NULLIF($10,'null')::jsonb,NULLIF($11,''),NULLIF($12,'null')::jsonb,NULLIF($13,''),NULLIF($14,''),$15,$16::jsonb,$17::jsonb,$18,$19,$20,$21)`

	SelectBuildByID = `
		SELECT tenant_id, id, app_id, status, trigger_json, source_json, dockerfile_path, context_dir,
		       stages_json, image_ref_json, COALESCE(registry_id,''), scan_json, COALESCE(retry_of_build_id,''),
		       COALESCE(failure_stage,''), failure_message, version, created_at, started_at, completed_at
		FROM deployment_orchestrator.builds
		WHERE tenant_id = $1 AND id = $2
		LIMIT 1`

	ListBuildsByAppCursor = `
		SELECT tenant_id, id, app_id, status, trigger_json, source_json, dockerfile_path, context_dir,
		       stages_json, image_ref_json, COALESCE(registry_id,''), scan_json, COALESCE(retry_of_build_id,''),
		       COALESCE(failure_stage,''), failure_message, version, created_at, started_at, completed_at
		FROM deployment_orchestrator.builds
		WHERE tenant_id = $1 AND app_id = $2
		  AND ($3 = '' OR status = $3)
		  AND ($4 = '' OR id > $4)
		ORDER BY id ASC
		LIMIT $5`

	UpdateBuildCancel = `
		UPDATE deployment_orchestrator.builds
		SET status = 'CANCELLED', completed_at = $3, version = version + 1
		WHERE tenant_id = $1 AND id = $2
  AND status IN ('QUEUED', 'CHECKING_OUT', 'BUILDING', 'TESTING', 'SCANNING', 'PUSHING')`

	ListExecutionLogsTail = `SELECT sequence, logged_at, stream, source, message FROM (
		SELECT sequence, logged_at, stream, source, message FROM deployment_orchestrator.execution_logs
		WHERE tenant_id = $1 AND resource_kind = $2 AND resource_id = $3 AND ($4 = '' OR stage = $4)
		ORDER BY sequence DESC, resource_kind, resource_id LIMIT $5) recent ORDER BY sequence ASC`

	ListExecutionLogs = `
		SELECT sequence, logged_at, stream, source, message
		FROM deployment_orchestrator.execution_logs
		WHERE tenant_id = $1 AND resource_kind = $2 AND resource_id = $3
		  AND ($4 = '' OR stage = $4)
		  AND sequence > $5
		ORDER BY sequence ASC, resource_kind, resource_id
		LIMIT $6`

	ListBuildArtifactsCursor = `
		SELECT tenant_id, id, kind, name, COALESCE(digest,''), size_bytes, location, immutable, created_at
		FROM deployment_orchestrator.build_artifacts
		WHERE tenant_id = $1 AND build_id = $2
		  AND ($3 = '' OR id > $3)
		ORDER BY id ASC
		LIMIT $4`

	SelectAppDeploymentNetwork = `
		SELECT mesh_enabled, COALESCE(domain_public_id, ''), COALESCE(path, ''), COALESCE(gateway_public_id, '')
		FROM deployment_orchestrator.application_deployment_network WHERE tenant_id = $1 AND deployment_id = $2`

	InsertAppDeploymentNetwork = `
		INSERT INTO deployment_orchestrator.application_deployment_network (tenant_id, deployment_id, mesh_enabled, domain_public_id, path, gateway_public_id)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''))`

	InsertAppDeployment = `
		INSERT INTO deployment_orchestrator.application_deployments (
			tenant_id, id, app_id, environment, target_json, image_json, runtime_json, strategy_json,
			status, phases_json, failure_json, rollback_json, build_id, previous_deployment_id, reason,
			requested_by_json, version, created_at, updated_at, completed_at
		) VALUES ($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7::jsonb,$8::jsonb,$9,$10::jsonb,NULLIF($11,'null')::jsonb,NULLIF($12,'null')::jsonb,NULLIF($13,''),NULLIF($14,''),$15,$16::jsonb,$17,$18,$19,$20)`

	SelectAppDeploymentByID = `
		SELECT tenant_id, id, app_id, environment, target_json, image_json, runtime_json, strategy_json,
		       status, phases_json, failure_json, rollback_json, COALESCE(build_id,''),
		       COALESCE(previous_deployment_id,''), reason, requested_by_json, version, created_at, updated_at, completed_at
		FROM deployment_orchestrator.application_deployments
		WHERE tenant_id = $1 AND id = $2
		LIMIT 1`

	SelectLatestReadyAppDeployment = `
		SELECT tenant_id, id, app_id, environment, target_json, image_json, runtime_json, strategy_json,
		       status, phases_json, failure_json, rollback_json, COALESCE(build_id,''),
		       COALESCE(previous_deployment_id,''), reason, requested_by_json, version, created_at, updated_at, completed_at
		FROM deployment_orchestrator.application_deployments
		WHERE tenant_id = $1 AND app_id = $2 AND environment = $3 AND status NOT IN ('AWAITING_APPROVAL', 'REJECTED')
		ORDER BY created_at DESC
		LIMIT 1`

	ListAppDeploymentsCursor = `
		SELECT tenant_id, id, app_id, environment, target_json, image_json, runtime_json, strategy_json,
		       status, phases_json, failure_json, rollback_json, COALESCE(build_id,''),
		       COALESCE(previous_deployment_id,''), reason, requested_by_json, version, created_at, updated_at, completed_at
		FROM deployment_orchestrator.application_deployments
		WHERE tenant_id = $1 AND app_id = $2
		  AND ($3 = '' OR environment = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR id > $5)
		ORDER BY id ASC
		LIMIT $6`

	UpdateAppDeploymentCancel = `
		UPDATE deployment_orchestrator.application_deployments
		SET status = 'CANCELLED', completed_at = $3, updated_at = $3, version = version + 1
		WHERE tenant_id = $1 AND id = $2`

	// One row per change of the current phase; the caller holds the deployment row lock, so sequences do not race.
	InsertDeploymentEvent = `
		INSERT INTO deployment_orchestrator.deployment_events (tenant_id, deployment_id, sequence, id, phase, severity, message)
		SELECT $1::varchar, $2::varchar, COALESCE(MAX(sequence), 0) + 1, $2::varchar || '-' || (COALESCE(MAX(sequence), 0) + 1), $3::varchar, $4::varchar, $5::text
		FROM deployment_orchestrator.deployment_events
		WHERE tenant_id = $1::varchar AND deployment_id = $2::varchar
		HAVING COALESCE((SELECT message FROM deployment_orchestrator.deployment_events
			WHERE tenant_id = $1::varchar AND deployment_id = $2::varchar ORDER BY sequence DESC LIMIT 1), '') <> $5::text`

	ListDeploymentEventsCursor = `
		SELECT id, sequence, phase, severity, message, occurred_at
		FROM deployment_orchestrator.deployment_events
		WHERE tenant_id = $1 AND deployment_id = $2 AND sequence > $3
		ORDER BY sequence ASC, deployment_id
		LIMIT $4`

	InsertComposeProject = `
		INSERT INTO deployment_orchestrator.compose_projects (
			tenant_id, id, name, host_id, app_id, environment, status, file_json, services_json, revision, last_operation_json, version, created_at, updated_at
		) VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8::jsonb,$9::jsonb,$10,NULLIF($11,'null')::jsonb,$12,$13,$14)`

	SelectComposeProjectByID = `
		SELECT tenant_id, id, name, host_id, COALESCE(app_id,''), environment, status, file_json, services_json, revision, last_operation_json, version, created_at, updated_at
		FROM deployment_orchestrator.compose_projects
		WHERE tenant_id = $1 AND id = $2
		LIMIT 1`

	ListComposeProjectsCursor = `
		SELECT tenant_id, id, name, host_id, COALESCE(app_id,''), environment, status, file_json, services_json, revision, last_operation_json, version, created_at, updated_at
		FROM deployment_orchestrator.compose_projects
		WHERE tenant_id = $1
		  AND ($2 = '' OR host_id = $2)
		  AND ($3 = '' OR app_id = $3)
		  AND ($4 = '' OR status = $4)
		  AND ($5 = '' OR id > $5)
		ORDER BY id ASC
		LIMIT $6`

	UpdateComposeProjectState = `
		UPDATE deployment_orchestrator.compose_projects
		SET status = $3,
		    last_operation_json = $4::jsonb,
		    revision = revision + 1,
		    version = version + 1,
		    updated_at = $5
		WHERE tenant_id = $1 AND id = $2`
)
