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
			status, endpoint_url, failure_reason, stages_json, created_at, updated_at,
			dockerfile_path, build_mode, repository_id, repository_owner, repository_name, ref, commit_sha,
			context_dir, repository_url, commit_message, commit_author, build_duration_ms, triggered_by,
			compose_file, compose_service, build_target, build_provider, ci_run_id, ci_run_url,
			build_started_at, build_finished_at, build_request_json,
			strategy_id, rolled_back_from_run_id, rollback_reason
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,
			$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,$41)`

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
		    updated_at = $7,
		    image_repository = $8,
		    image_digest = $9,
		    build_provider = $10,
		    ci_run_id = $11,
		    ci_run_url = $12,
		    build_started_at = $13,
		    build_finished_at = $14,
		    build_duration_ms = $15
		WHERE tenant_id = $1 AND id = $2`

	SelectDeploymentRunByID = `
		SELECT id, tenant_id, service_name, namespace, environment,
		       image_repository, image_digest, port, replicas, strategy,
		       status, endpoint_url, failure_reason, stages_json, created_at, updated_at,
		       dockerfile_path, build_mode, repository_id, repository_owner, repository_name, ref, commit_sha,
		       context_dir, repository_url, commit_message, commit_author, build_duration_ms, triggered_by,
		       compose_file, compose_service, build_target, build_provider, ci_run_id, ci_run_url,
		       build_started_at, build_finished_at, build_request_json,
		       strategy_id, rolled_back_from_run_id, rollback_reason
		FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1 AND id = $2`

	ListDeploymentRunsByTenant = `
		SELECT id, tenant_id, service_name, namespace, environment,
		       image_repository, image_digest, port, replicas, strategy,
		       status, endpoint_url, failure_reason, stages_json, created_at, updated_at,
		       dockerfile_path, build_mode, repository_id, repository_owner, repository_name, ref, commit_sha,
		       context_dir, repository_url, commit_message, commit_author, build_duration_ms, triggered_by,
		       compose_file, compose_service, build_target, build_provider, ci_run_id, ci_run_url,
		       build_started_at, build_finished_at, build_request_json,
		       strategy_id, rolled_back_from_run_id, rollback_reason
		FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1
		  AND ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM deployment_orchestrator.deployment_runs WHERE tenant_id = $1 AND id = $2))
		ORDER BY created_at DESC, id DESC
		LIMIT $3`

	SelectReadyPlatformBuild = `
		SELECT EXISTS (
		    SELECT 1 FROM deployment_orchestrator.deployment_runs
		    WHERE tenant_id = $1 AND service_name = $2 AND image_repository = $3 AND image_digest = $4
		      AND status = 'READY' AND build_mode IN ('server', 'ci'))`

	SelectPreviousReadyRun = `
		SELECT prev.id, prev.tenant_id, prev.service_name, prev.namespace, prev.environment,
		       prev.image_repository, prev.image_digest, prev.port, prev.replicas, prev.strategy,
		       prev.status, prev.endpoint_url, prev.failure_reason, prev.stages_json, prev.created_at, prev.updated_at,
		       prev.dockerfile_path, prev.build_mode, prev.repository_id, prev.repository_owner, prev.repository_name, prev.ref, prev.commit_sha,
		       prev.context_dir, prev.repository_url, prev.commit_message, prev.commit_author, prev.build_duration_ms, prev.triggered_by,
		       prev.compose_file, prev.compose_service, prev.build_target, prev.build_provider, prev.ci_run_id, prev.ci_run_url,
		       prev.build_started_at, prev.build_finished_at, prev.build_request_json,
		       prev.strategy_id, prev.rolled_back_from_run_id, prev.rollback_reason
		FROM deployment_orchestrator.deployment_runs cur
		JOIN deployment_orchestrator.deployment_runs prev
		  ON prev.tenant_id = cur.tenant_id AND prev.service_name = cur.service_name AND prev.environment = cur.environment AND prev.namespace = cur.namespace
		WHERE cur.tenant_id = $1 AND cur.id = $2
		  AND prev.status = 'READY' AND prev.image_digest <> '' AND prev.id <> cur.id
		  AND prev.image_digest <> cur.image_digest AND prev.rolled_back_from_run_id IS NULL
		  AND prev.id IS DISTINCT FROM cur.rolled_back_from_run_id
		  AND (prev.created_at, prev.id) < (cur.created_at, cur.id)
		ORDER BY prev.created_at DESC, prev.id DESC
		LIMIT 1`

	SelectRollbackRunFor = `
		SELECT id, tenant_id, service_name, namespace, environment,
		       image_repository, image_digest, port, replicas, strategy,
		       status, endpoint_url, failure_reason, stages_json, created_at, updated_at,
		       dockerfile_path, build_mode, repository_id, repository_owner, repository_name, ref, commit_sha,
		       context_dir, repository_url, commit_message, commit_author, build_duration_ms, triggered_by,
		       compose_file, compose_service, build_target, build_provider, ci_run_id, ci_run_url,
		       build_started_at, build_finished_at, build_request_json,
		       strategy_id, rolled_back_from_run_id, rollback_reason
		FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1 AND rolled_back_from_run_id = $2 AND status NOT IN ('FAILED', 'BLOCKED')
		ORDER BY created_at DESC, id DESC
		LIMIT 1`

	EnableReaperScan = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.reaper_scan', 'on', true)`

	ListRunsAwaitingOutcome = `
		SELECT r.id, r.tenant_id, r.service_name, r.namespace, r.environment,
		       r.image_repository, r.image_digest, r.port, r.replicas, r.strategy,
		       r.status, r.endpoint_url, r.failure_reason, r.stages_json, r.created_at, r.updated_at,
		       r.dockerfile_path, r.build_mode, r.repository_id, r.repository_owner, r.repository_name, r.ref, r.commit_sha,
		       r.context_dir, r.repository_url, r.commit_message, r.commit_author, r.build_duration_ms, r.triggered_by,
		       r.compose_file, r.compose_service, r.build_target, r.build_provider, r.ci_run_id, r.ci_run_url,
		       r.build_started_at, r.build_finished_at, r.build_request_json,
		       r.strategy_id, r.rolled_back_from_run_id, r.rollback_reason
		FROM deployment_orchestrator.deployment_runs r
		WHERE r.status NOT IN ('READY', 'BLOCKED', 'FAILED')
		  AND NOT (r.status = 'PENDING' AND r.image_digest = '' AND r.build_mode IN ('server', 'ci'))
		  AND r.updated_at < $1
		  AND NOT EXISTS (
		      SELECT 1 FROM deployment_orchestrator.process_outcome p
		      WHERE p.tenant_id = r.tenant_id AND p.run_id = r.id)
		ORDER BY r.updated_at ASC
		LIMIT $2`

	ListRunsAwaitingBuild = `
		SELECT r.id, r.tenant_id, r.service_name, r.namespace, r.environment,
		       r.image_repository, r.image_digest, r.port, r.replicas, r.strategy,
		       r.status, r.endpoint_url, r.failure_reason, r.stages_json, r.created_at, r.updated_at,
		       r.dockerfile_path, r.build_mode, r.repository_id, r.repository_owner, r.repository_name, r.ref, r.commit_sha,
		       r.context_dir, r.repository_url, r.commit_message, r.commit_author, r.build_duration_ms, r.triggered_by,
		       r.compose_file, r.compose_service, r.build_target, r.build_provider, r.ci_run_id, r.ci_run_url,
		       r.build_started_at, r.build_finished_at, r.build_request_json,
		       r.strategy_id, r.rolled_back_from_run_id, r.rollback_reason
		FROM (
		    SELECT q.*, ROW_NUMBER() OVER (PARTITION BY q.tenant_id ORDER BY q.created_at ASC) AS tenant_rank
		    FROM deployment_orchestrator.deployment_runs q
		    WHERE q.status = 'PENDING' AND q.image_digest = '' AND q.build_mode IN ('server', 'ci')
		      AND (q.build_claimed_at IS NULL OR q.build_claimed_at < $1)
		) r
		ORDER BY r.tenant_rank ASC, r.created_at ASC
		LIMIT $2`

	ClaimRunBuild = `
		UPDATE deployment_orchestrator.deployment_runs
		SET build_claimed_at = $3
		WHERE tenant_id = $1 AND id = $2 AND status = 'PENDING' AND image_digest = ''
		  AND (build_claimed_at IS NULL OR build_claimed_at < $4)`

	ReleaseRunBuild = `
		UPDATE deployment_orchestrator.deployment_runs
		SET build_claimed_at = $3
		WHERE tenant_id = $1 AND id = $2 AND status = 'PENDING' AND image_digest = ''
		  AND build_claimed_at = $4`

	LockRunBuildClaim = `
		SELECT 1 FROM deployment_orchestrator.deployment_runs
		WHERE tenant_id = $1 AND id = $2 AND status = 'PENDING' AND build_claimed_at = $3
		FOR UPDATE`

	UpdateRunBuildProgress = `
		UPDATE deployment_orchestrator.deployment_runs
		SET stages_json = $4,
		    updated_at = $5,
		    ci_run_id = $6,
		    ci_run_url = $7,
		    build_started_at = $8,
		    build_claimed_at = $9
		WHERE tenant_id = $1 AND id = $2 AND status = 'PENDING' AND image_digest = ''
		  AND build_claimed_at = $3`

	InsertOutboxEventOnce = `
		INSERT INTO deployment_orchestrator.outbox (
			id, tenant_id, aggregate_id, event_type, schema_version,
			visibility, payload, occurred_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (tenant_id, id) DO NOTHING`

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

const (
	RelayReadScope   = `SET LOCAL ROLE svc_platform_worker; SELECT set_config('app.statement_scope', 'platform', true)`
	RelayResetScope  = `RESET ROLE; SELECT set_config('app.statement_scope', '', true)`
	RelayTenantScope = `SELECT set_config('role', 'svc_deployment_orchestrator', true), set_config('app.current_tenant_id', $1, true)`
	RelaySelect      = `SELECT id, tenant_id, event_type, 'deployment/' || aggregate_id, payload::text, occurred_at, headers::text FROM deployment_orchestrator.outbox WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayMark        = `UPDATE deployment_orchestrator.outbox SET published_at = now() WHERE tenant_id = $1 AND id = $2`
	RelayFail        = `UPDATE deployment_orchestrator.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2 RETURNING attempts`
)
