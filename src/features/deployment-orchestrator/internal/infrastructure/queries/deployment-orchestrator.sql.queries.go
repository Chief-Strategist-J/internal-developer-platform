/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR SQL QUERIES (V.3 role 10, DC-12)

 1. Role:
    - Centralizes all SQL statements and FLOW_CHECK_* invariant queries for deployment_orchestrator.
 2. Invariants:
    - Zero inline SQL in repository adapters; zero inline comments below this header.
*/
package queries

const (
	SetTenantContext = `SELECT set_config('app.current_tenant', $1, true)`

	InsertDeploymentRun = `
		INSERT INTO deployment_orchestrator.deployment_runs (
			id, tenant_id, service_name, namespace, environment,
			image_repository, image_digest, port, replicas, strategy,
			status, endpoint_url, failure_reason, stages_json, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`

	InsertDeploymentRunTransition = `
		INSERT INTO deployment_orchestrator.deployment_run_transitions (
			id, tenant_id, run_id, from_status, to_status, reason
		) VALUES ($1, $2, $3, $4, $5, $6)`

	UpdateDeploymentRun = `
		UPDATE deployment_orchestrator.deployment_runs
		SET status = $3,
		    endpoint_url = $4,
		    failure_reason = $5,
		    stages_json = $6,
		    version = version + 1,
		    updated_at = $7
		WHERE tenant_id = $1 AND id = $2`

	SelectDeploymentRunByID = `
		SELECT id, tenant_id, service_name, namespace, environment,
		       image_repository, image_digest, port, replicas, strategy,
		       status, endpoint_url, failure_reason, stages_json, created_at, updated_at
		FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1 AND id = $2`

	ListDeploymentRunsByTenant = `
		SELECT id, tenant_id, service_name, namespace, environment,
		       image_repository, image_digest, port, replicas, strategy,
		       status, endpoint_url, failure_reason, stages_json, created_at, updated_at
		FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1
		ORDER BY created_at DESC
		LIMIT 50`

	FlowCheckDeploymentRunsWithoutTransitions = `
		SELECT r.id
		FROM deployment_orchestrator.deployment_runs r
		LEFT JOIN deployment_orchestrator.deployment_run_transitions t
		       ON t.tenant_id = r.tenant_id AND t.run_id = r.id
		WHERE r.status <> 'PENDING' AND t.id IS NULL`
)
