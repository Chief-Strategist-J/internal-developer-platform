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
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING`

	SelectDeploymentRunStatusByID = `
		SELECT status
		FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1 AND id = $2
		FOR UPDATE`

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

	EnableReaperScan = `SELECT set_config('app.reaper_scan', 'on', true)`

	ListRunsAwaitingOutcome = `
		SELECT r.id, r.tenant_id, r.service_name, r.namespace, r.environment,
		       r.image_repository, r.image_digest, r.port, r.replicas, r.strategy,
		       r.status, r.endpoint_url, r.failure_reason, r.stages_json, r.created_at, r.updated_at
		FROM deployment_orchestrator.deployment_runs r
		WHERE r.status NOT IN ('READY', 'BLOCKED', 'FAILED')
		  AND r.updated_at < $1
		  AND NOT EXISTS (
		      SELECT 1 FROM deployment_orchestrator.process_outcome p
		      WHERE p.tenant_id = r.tenant_id AND p.run_id = r.id)
		ORDER BY r.updated_at ASC
		LIMIT $2`

	FlowCheckDeploymentRunsWithoutTransitions = `
		SELECT r.id
		FROM deployment_orchestrator.deployment_runs r
		LEFT JOIN deployment_orchestrator.deployment_run_transitions t
		       ON t.tenant_id = r.tenant_id AND t.run_id = r.id
		WHERE r.status <> 'PENDING' AND t.id IS NULL`

	InsertStepResult = `
		INSERT INTO deployment_orchestrator.step_results (
			id, tenant_id, step_key, step_contract, outcome_class,
			succeeded, output_json, fencing_token, created_at, expires_at, reason
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (tenant_id, step_key) DO UPDATE SET
			id = EXCLUDED.id, step_contract = EXCLUDED.step_contract,
			outcome_class = EXCLUDED.outcome_class, succeeded = EXCLUDED.succeeded,
			output_json = EXCLUDED.output_json, fencing_token = EXCLUDED.fencing_token,
			created_at = EXCLUDED.created_at, expires_at = EXCLUDED.expires_at, reason = EXCLUDED.reason
		WHERE deployment_orchestrator.step_results.expires_at <= NOW()`

	SelectStepResultByKey = `
		SELECT id, tenant_id, step_key, step_contract, outcome_class,
		       succeeded, output_json, fencing_token, reason
		FROM deployment_orchestrator.step_results
		WHERE tenant_id = $1 AND step_key = $2 AND expires_at > NOW()`

	InsertProcessOutcome = `
		INSERT INTO deployment_orchestrator.process_outcome (
			id, tenant_id, process_id, instance_id, run_id,
			outcome, reason, endpoint_url, stages_json, recorded_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (tenant_id, process_id, instance_id) DO NOTHING`

	InsertOutboxEvent = `
		INSERT INTO deployment_orchestrator.outbox (
			id, tenant_id, aggregate_id, event_type, schema_version,
			visibility, payload, occurred_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

	SelectOutboxEventsByTenant = `
		SELECT id, tenant_id, aggregate_id, event_type, schema_version,
		       visibility, payload, occurred_at
		FROM deployment_orchestrator.outbox
		WHERE tenant_id = $1
		ORDER BY occurred_at DESC
		LIMIT 100`

	FlowCheckProcessOutcomesWithoutOutbox = `
		SELECT p.id
		FROM deployment_orchestrator.process_outcome p
		LEFT JOIN deployment_orchestrator.outbox o
		       ON o.tenant_id = p.tenant_id AND o.aggregate_id = p.run_id
		WHERE o.id IS NULL`
)
