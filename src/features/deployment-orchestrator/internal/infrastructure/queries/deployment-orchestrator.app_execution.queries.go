/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION QUERIES (V.3 role 10, SQL-0)

 1. Role:
    - SQL for finding unfinished Kubernetes application deployments and recording their progress and outcome.
 2. Invariants:
    - Writes are version-guarded so a cancel or another replica wins; zero inline comments below this header.
*/
package queries

const (
	ListExecutableAppDeployments = `
		SELECT d.tenant_id, d.id, EXISTS (
			SELECT 1 FROM deployment_orchestrator.application_deployments n
			WHERE n.tenant_id = d.tenant_id AND n.app_id = d.app_id AND n.environment = d.environment
			  AND (n.created_at, n.id) > (d.created_at, d.id) AND n.status NOT IN ('AWAITING_APPROVAL', 'REJECTED')
		), COALESCE(d.approval_decided_at, d.created_at) <= NOW() - make_interval(secs => $1)
		FROM deployment_orchestrator.application_deployments d
		WHERE d.status IN ('PENDING', 'HEALTH_CHECKING') AND d.target_json->>'type' = 'KUBERNETES'
		  AND (d.executor_lease_until IS NULL OR d.executor_lease_until <= NOW())
		ORDER BY d.executor_lease_until ASC NULLS FIRST, d.created_at, d.id
		LIMIT $2`

	ClaimAppDeployment = `
		UPDATE deployment_orchestrator.application_deployments
		SET executor_lease_until = NOW() + make_interval(secs => $3)
		WHERE tenant_id = $1 AND id = $2 AND status IN ('PENDING', 'HEALTH_CHECKING')
		  AND (executor_lease_until IS NULL OR executor_lease_until <= NOW())`

	UpdateAppDeploymentProgress = `
		UPDATE deployment_orchestrator.application_deployments
		SET status = $4, phases_json = $5::jsonb, failure_json = NULLIF($6,'null')::jsonb,
		    completed_at = CASE WHEN $7 THEN NOW() END, updated_at = NOW(), version = version + 1, executor_lease_until = NOW()
		WHERE tenant_id = $1 AND id = $2 AND version = $3`

	UpdateDeploymentOperation = `
		UPDATE deployment_orchestrator.async_operations
		SET status = $3, updated_at = NOW(), completed_at = NOW()
		WHERE tenant_id = $1 AND resource_id = $2 AND kind = 'DEPLOYMENT_CREATE'`

	UpdateEnvironmentCurrentDeployment = `
		UPDATE deployment_orchestrator.app_environments
		SET current_deployment_id = $4
		WHERE tenant_id = $1 AND app_id = $2 AND name = $3`
)

const (
	DecideAppDeployment = `
		UPDATE deployment_orchestrator.application_deployments
		SET status = $4::varchar, failure_json = NULLIF($5,'null')::jsonb, approval_decided_by = $6, approval_decided_at = NOW(),
		    completed_at = CASE WHEN $4::varchar = 'REJECTED' THEN NOW() END, updated_at = NOW(), version = version + 1
		WHERE tenant_id = $1 AND id = $2 AND version = $3 AND status = 'AWAITING_APPROVAL'`

	ListAwaitingApprovalCursor = `
		SELECT tenant_id, id, app_id, environment, target_json, image_json, runtime_json, strategy_json,
		       status, phases_json, failure_json, rollback_json, COALESCE(build_id,''),
		       COALESCE(previous_deployment_id,''), reason, requested_by_json, version, created_at, updated_at, completed_at
		FROM deployment_orchestrator.application_deployments
		WHERE tenant_id = $1 AND status = 'AWAITING_APPROVAL' AND ($2 = '' OR id > $2)
		ORDER BY id ASC
		LIMIT $3`
)
