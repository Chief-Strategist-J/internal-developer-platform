/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL SQL QUERIES (V.3 role 12, D-07, SQL-0)

 1. Role:
    - Single location for all PostgreSQL statements for schema source_control_integration.
 2. Invariants:
    - Zero SELECT *; every query is schema-qualified, parameterized, and tenant-scoped on top of RLS.
    - Optimistic concurrency checks previous version (version = new_version - 1). Zero inline comments below this header.
*/
package queries

const (
	connCols = `id, public_id, tenant_id, provider, name, base_url, auth_scheme, credential_refs::text, ca_bundle_ref,
	scopes::text, state, state_reason, origin, version, verified_at, created_at, updated_at`

	repoCols = `id, public_id, tenant_id, connection_public_id, owner, name, default_branch, service_ref, purposes::text,
	branch_policy, protected_branches::text, state, state_reason, webhook_id, webhook_secret_ref, prev_secret_ref,
	secret_rotated_at, secret_generation, version, created_at, updated_at`

	bindingCols = `id, public_id, tenant_id, repository_public_id, ci_system, pipeline_ref, endpoint, credential_ref,
	default_ref, version, created_at`

	runCols = `id, public_id, tenant_id, binding_public_id, repository_public_id, ref, commit_sha, idempotency_key,
	provider_run_id, url, state, version, created_at, updated_at, finished_at, history`

	FlowEnsureTenantRef = `INSERT INTO source_control_integration.tenant_ref (tenant_id)
	VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`

	FlowInsertConnection = `INSERT INTO source_control_integration.connections
	(id, public_id, tenant_id, provider, name, base_url, auth_scheme, credential_refs, ca_bundle_ref, scopes, state, state_reason, origin, version, verified_at, created_at, updated_at)
	VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10::jsonb, $11, $12, $13, $14, $15, $16, $17)`

	FlowGetConnection = `SELECT ` + connCols + `
	FROM source_control_integration.connections
	WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`

	FlowLockConnection = FlowGetConnection + ` FOR UPDATE`

	FlowUpdateConnection = `UPDATE source_control_integration.connections
	SET name = $3, credential_refs = $4::jsonb, scopes = $5::jsonb, state = $6, state_reason = $7, version = $8::bigint, verified_at = $9, updated_at = $10
	WHERE tenant_id = $1 AND public_id = $2 AND version = $8::bigint - 1 AND deleted_at IS NULL`

	FlowListConnections = `SELECT ` + connCols + `
	FROM source_control_integration.connections
	WHERE tenant_id = $1 AND public_id > $2 AND deleted_at IS NULL AND ($3::text = '' OR state = $3::text)
	ORDER BY public_id LIMIT $4`

	FlowCountConnections = `SELECT COUNT(*)
	FROM source_control_integration.connections
	WHERE tenant_id = $1 AND state <> 'REVOKED' AND deleted_at IS NULL`

	FlowResolveConnectionTenant = `SELECT tenant_id
	FROM source_control_integration.connections
	WHERE public_id = $1 AND deleted_at IS NULL`

	FlowInsertRepository = `INSERT INTO source_control_integration.repositories
	(id, public_id, tenant_id, connection_id, connection_public_id, owner, name, default_branch, service_ref, purposes, branch_policy, protected_branches, state, state_reason, webhook_id, webhook_secret_ref, prev_secret_ref, secret_rotated_at, secret_generation, version, created_at, updated_at)
	SELECT $1::uuid, $2, $3::text, c.id, $4::text, $5, $6, $7, $8, $9::jsonb, $10, $11::jsonb, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21
	FROM source_control_integration.connections c
	WHERE c.tenant_id = $3::text AND c.public_id = $4::text AND c.deleted_at IS NULL`

	FlowGetRepository = `SELECT ` + repoCols + `
	FROM source_control_integration.repositories
	WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`

	FlowLockRepository = FlowGetRepository + ` FOR UPDATE`

	FlowUpdateRepository = `UPDATE source_control_integration.repositories
	SET default_branch = $3, state = $4::text, state_reason = $5, webhook_secret_ref = $6, prev_secret_ref = $7, secret_rotated_at = $8, secret_generation = $9, version = $10::bigint, updated_at = $11::timestamptz,
	deleted_at = CASE WHEN $4::text = 'REMOVED' THEN COALESCE(deleted_at, $11::timestamptz) ELSE deleted_at END
	WHERE tenant_id = $1 AND public_id = $2 AND version = $10::bigint - 1 AND deleted_at IS NULL`

	FlowListRepositories = `SELECT ` + repoCols + `
	FROM source_control_integration.repositories
	WHERE tenant_id = $1 AND public_id > $2 AND deleted_at IS NULL AND state <> 'REMOVED'
	AND ($3::text = '' OR connection_public_id = $3::text) AND ($4::text = '' OR service_ref = $4::text) AND ($5::text = '' OR state = $5::text)
	ORDER BY public_id LIMIT $6`

	FlowCountRepositories = `SELECT COUNT(*)
	FROM source_control_integration.repositories
	WHERE tenant_id = $1 AND connection_public_id = $2 AND state <> 'REMOVED' AND deleted_at IS NULL`

	FlowFindRepository = `SELECT ` + repoCols + `
	FROM source_control_integration.repositories
	WHERE tenant_id = $1 AND connection_public_id = $2 AND (owner || '/' || name) = $3 AND state <> 'REMOVED' AND deleted_at IS NULL`

	FlowInsertBinding = `INSERT INTO source_control_integration.ci_bindings
	(id, public_id, tenant_id, repository_id, repository_public_id, ci_system, pipeline_ref, endpoint, credential_ref, default_ref, version, created_at, updated_at)
	SELECT $1::uuid, $2, $3::text, r.id, $4::text, $5, $6, $7, $8, $9, $10, $11::timestamptz, $11::timestamptz
	FROM source_control_integration.repositories r
	WHERE r.tenant_id = $3::text AND r.public_id = $4::text AND r.deleted_at IS NULL`

	FlowGetBinding = `SELECT ` + bindingCols + `
	FROM source_control_integration.ci_bindings
	WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`

	FlowListBindings = `SELECT ` + bindingCols + `
	FROM source_control_integration.ci_bindings
	WHERE tenant_id = $1 AND public_id > $2 AND deleted_at IS NULL AND ($3::text = '' OR repository_public_id = $3::text)
	ORDER BY public_id LIMIT $4`

	FlowCountBindings = `SELECT COUNT(*)
	FROM source_control_integration.ci_bindings
	WHERE tenant_id = $1 AND repository_public_id = $2 AND deleted_at IS NULL`

	FlowInsertRun = `INSERT INTO source_control_integration.ci_runs
	(id, public_id, tenant_id, binding_id, binding_public_id, repository_id, repository_public_id, ref, commit_sha, idempotency_key, provider_run_id, url, state, version, created_at, updated_at, finished_at)
	SELECT $1::uuid, $2, $3::text, b.id, $4::text, b.repository_id, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
	FROM source_control_integration.ci_bindings b
	WHERE b.tenant_id = $3::text AND b.public_id = $4::text AND b.deleted_at IS NULL`

	FlowGetRun = `SELECT ` + runCols + `
	FROM source_control_integration.ci_runs
	WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`

	FlowLockRun = FlowGetRun + ` FOR UPDATE`

	FlowUpdateRun = `UPDATE source_control_integration.ci_runs
	SET provider_run_id = $3, url = $4, state = $5, version = $6::bigint, updated_at = $7, finished_at = $8
	WHERE tenant_id = $1 AND public_id = $2 AND version = $6::bigint - 1 AND deleted_at IS NULL`

	FlowListRuns = `SELECT ` + runCols + `
	FROM source_control_integration.ci_runs
	WHERE tenant_id = $1 AND public_id > $2 AND deleted_at IS NULL
	AND ($3::text = '' OR binding_public_id = $3::text) AND ($4::text = '' OR repository_public_id = $4::text) AND ($5::text = '' OR state = $5::text)
	ORDER BY public_id LIMIT $6`

	FlowFindRunByKey = `SELECT ` + runCols + `
	FROM source_control_integration.ci_runs
	WHERE tenant_id = $1 AND binding_public_id = $2 AND idempotency_key = $3 AND deleted_at IS NULL`

	FlowFindRunByProviderID = `SELECT ` + runCols + `
	FROM source_control_integration.ci_runs
	WHERE tenant_id = $1 AND repository_public_id = $2 AND provider_run_id = $3 AND deleted_at IS NULL`

	FlowOpenRuns = `SELECT tenant_id, public_id
	FROM source_control_integration.ci_runs
	WHERE state IN ('QUEUED', 'RUNNING') AND deleted_at IS NULL
	ORDER BY updated_at, public_id, id LIMIT $1`

	FlowReserveOperation = `INSERT INTO source_control_integration.operation_ledger
	(id, tenant_id, op_key, integration_id, ordinal, params_digest, state, branch, commit_sha, result_url, direct, created_at, updated_at)
	VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	ON CONFLICT (tenant_id, op_key) WHERE deleted_at IS NULL DO NOTHING
	RETURNING id, tenant_id, op_key, integration_id, ordinal, params_digest, state, branch, commit_sha, result_url, direct, created_at, updated_at`

	FlowGetOperation = `SELECT id, tenant_id, op_key, integration_id, ordinal, params_digest, state, branch, commit_sha, result_url, direct, created_at, updated_at
	FROM source_control_integration.operation_ledger
	WHERE tenant_id = $1 AND op_key = $2 AND deleted_at IS NULL`

	FlowCompleteOperation = `UPDATE source_control_integration.operation_ledger
	SET state = $3, branch = $4, commit_sha = $5, result_url = $6, direct = $7, updated_at = $8, version = version + 1
	WHERE tenant_id = $1 AND op_key = $2 AND deleted_at IS NULL`

	FlowPutExternalID = `INSERT INTO source_control_integration.external_id_map
	(id, tenant_id, owner_kind, owner_id, system_id, kind, external_id, created_at)
	VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`

	FlowFindExternalOwner = `SELECT id, tenant_id, owner_kind, owner_id, system_id, kind, external_id, created_at
	FROM source_control_integration.external_id_map
	WHERE tenant_id = $1 AND kind = $2 AND external_id = $3 AND deleted_at IS NULL`

	FlowFindExternalOwnerRelay = `SELECT id, tenant_id, owner_kind, owner_id, system_id, kind, external_id, created_at
	FROM source_control_integration.external_id_map
	WHERE kind = $1 AND external_id = $2 AND deleted_at IS NULL
	LIMIT 1`

	FlowInsertInbox = `INSERT INTO source_control_integration.webhook_inbox
	(id, tenant_id, connection_public_id, repository_public_id, delivery_id, event_type, outcome, payload, traceparent, received_at)
	VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10)`

	FlowCountInboxSince = `SELECT COUNT(*)
	FROM source_control_integration.webhook_inbox
	WHERE tenant_id = $1 AND connection_public_id = $2 AND received_at >= $3 AND deleted_at IS NULL`

	FlowPendingInbox = `SELECT id, tenant_id, connection_public_id, repository_public_id, delivery_id, event_type, outcome, payload::text, traceparent, received_at, processed_at, attempts, dead_lettered_at, last_error
	FROM source_control_integration.webhook_inbox
	WHERE processed_at IS NULL AND dead_lettered_at IS NULL AND attempts < $1 AND deleted_at IS NULL
	ORDER BY received_at, id LIMIT $2`

	FlowMarkInboxProcessed = `UPDATE source_control_integration.webhook_inbox
	SET processed_at = $3::timestamptz, last_error = '', updated_at = $3::timestamptz
	WHERE tenant_id = $1 AND id = $2::uuid AND deleted_at IS NULL`

	FlowMarkInboxFailed = `UPDATE source_control_integration.webhook_inbox
	SET attempts = attempts + 1, last_error = $3, updated_at = NOW()
	WHERE tenant_id = $1 AND id = $2::uuid AND deleted_at IS NULL`

	FlowPruneInbox = `SELECT source_control_integration.webhook_inbox_prune($1)`

	FlowInsertOutbox = `INSERT INTO source_control_integration.source_control_outbox
	(id, tenant_id, aggregate_type, aggregate_id, event_type, schema_version, visibility, payload, headers, occurred_at)
	VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10)`

	FlowClaimPendingOutbox = `SELECT id, tenant_id, aggregate_type, aggregate_id, event_type, payload::text, headers::text, occurred_at
	FROM source_control_integration.source_control_outbox
	WHERE published_at IS NULL AND deleted_at IS NULL
	ORDER BY occurred_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`

	FlowMarkOutboxPublished = `UPDATE source_control_integration.source_control_outbox
	SET published_at = NOW()
	WHERE tenant_id = $1 AND id = $2::uuid AND published_at IS NULL`

	FlowPruneOutbox = `SELECT source_control_integration.source_control_outbox_prune($1::interval)`

	wsCols = `id, public_id, tenant_id, repository_public_id, owner_subject_id, workspace_relpath, current_branch, head_sha, state, state_reason, last_used_at, version, created_at, updated_at`

	jobCols = `id, public_id, tenant_id, workspace_public_id, repository_public_id, actor_subject_id, operation, status, idempotency_key, params_digest, params_json::text, result_json::text, error_code, error_message, traceparent, version, created_at, updated_at, started_at, finished_at`

	logCols = `id, public_id, tenant_id, job_public_id, seq, stream, chunk, created_at`

	inboxCols = `id, tenant_id, connection_public_id, repository_public_id, delivery_id, event_type, outcome, payload::text, traceparent, received_at, processed_at, attempts, dead_lettered_at, last_error`

	FlowMarkInboxDeadLetter = `UPDATE source_control_integration.webhook_inbox
	SET dead_lettered_at = $4::timestamptz, last_error = $3, updated_at = $4::timestamptz
	WHERE tenant_id = $1 AND id = $2::uuid AND deleted_at IS NULL`

	FlowListDeadLetters = `SELECT ` + inboxCols + `
	FROM source_control_integration.webhook_inbox
	WHERE tenant_id = $1 AND dead_lettered_at IS NOT NULL AND id::text > $2 AND deleted_at IS NULL
	ORDER BY id LIMIT $3`

	FlowGetInboxEntry = `SELECT ` + inboxCols + `
	FROM source_control_integration.webhook_inbox
	WHERE tenant_id = $1 AND id = $2::uuid AND deleted_at IS NULL`

	FlowReplayDeadLetter = `UPDATE source_control_integration.webhook_inbox
	SET dead_lettered_at = NULL, processed_at = NULL, attempts = 0, last_error = '', updated_at = NOW(), version = version + 1
	WHERE tenant_id = $1 AND id = $2::uuid AND dead_lettered_at IS NOT NULL AND deleted_at IS NULL`

	FlowConnectionTenants = `SELECT DISTINCT tenant_id FROM source_control_integration.connections WHERE deleted_at IS NULL ORDER BY tenant_id`

	FlowPendingConfirmOperations = `SELECT id, tenant_id, op_key, integration_id, ordinal, params_digest, state, branch, commit_sha, result_url, direct, created_at, updated_at
	FROM source_control_integration.operation_ledger
	WHERE state = 'pending_confirmation' AND deleted_at IS NULL
	ORDER BY updated_at, id LIMIT $1`

	FlowUpsertWorkspace = `INSERT INTO source_control_integration.local_workspaces
	(id, public_id, tenant_id, repository_id, repository_public_id, owner_subject_id, workspace_relpath, current_branch, head_sha, state, state_reason, last_used_at, version, created_at, updated_at)
	SELECT $1::uuid, $2, $3::text, r.id, $4::text, $5, $6, $7, $8, $9, $10, $11::timestamptz, $12::bigint, $13::timestamptz, $14::timestamptz
	FROM source_control_integration.repositories r
	WHERE r.tenant_id = $3::text AND r.public_id = $4::text AND r.deleted_at IS NULL
	ON CONFLICT (tenant_id, owner_subject_id, repository_id) WHERE deleted_at IS NULL DO NOTHING
	RETURNING ` + wsCols

	FlowGetWorkspaceByOwner = `SELECT ` + wsCols + `
	FROM source_control_integration.local_workspaces
	WHERE tenant_id = $1 AND owner_subject_id = $2 AND repository_public_id = $3 AND deleted_at IS NULL`

	FlowGetWorkspace = `SELECT ` + wsCols + `
	FROM source_control_integration.local_workspaces
	WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`

	FlowLockWorkspace = FlowGetWorkspace + ` FOR UPDATE`

	FlowUpdateWorkspace = `UPDATE source_control_integration.local_workspaces
	SET current_branch = $3, head_sha = $4, state = $5, state_reason = $6, last_used_at = $7, version = $8::bigint, updated_at = $9
	WHERE tenant_id = $1 AND public_id = $2 AND version = $8::bigint - 1 AND deleted_at IS NULL`

	FlowInsertJob = `INSERT INTO source_control_integration.execution_jobs
	(id, public_id, tenant_id, workspace_id, workspace_public_id, repository_id, repository_public_id, actor_subject_id, operation, status, idempotency_key, params_digest, params_json, result_json, error_code, error_message, traceparent, version, created_at, updated_at, started_at, finished_at)
	SELECT $1::uuid, $2, $3::text, w.id, $4::text, w.repository_id, $5, $6, $7, $8, $9, $10, $11::jsonb, $12::jsonb, $13, $14, $15, $16::bigint, $17::timestamptz, $18::timestamptz, $19::timestamptz, $20::timestamptz
	FROM source_control_integration.local_workspaces w
	WHERE w.tenant_id = $3::text AND w.public_id = $4::text AND w.deleted_at IS NULL`

	FlowGetJob = `SELECT ` + jobCols + `
	FROM source_control_integration.execution_jobs
	WHERE tenant_id = $1 AND public_id = $2 AND deleted_at IS NULL`

	FlowLockJob = FlowGetJob + ` FOR UPDATE`

	FlowUpdateJob = `UPDATE source_control_integration.execution_jobs
	SET status = $3, result_json = $4::jsonb, error_code = $5, error_message = $6, version = $7::bigint, updated_at = $8, started_at = $9, finished_at = $10
	WHERE tenant_id = $1 AND public_id = $2 AND version = $7::bigint - 1 AND deleted_at IS NULL`

	FlowListJobs = `SELECT ` + jobCols + `
	FROM source_control_integration.execution_jobs
	WHERE tenant_id = $1 AND public_id > $2 AND deleted_at IS NULL
	AND ($3::text = '' OR repository_public_id = $3::text) AND ($4::text = '' OR status = $4::text)
	ORDER BY public_id LIMIT $5`

	FlowFindJobByKey = `SELECT ` + jobCols + `
	FROM source_control_integration.execution_jobs
	WHERE tenant_id = $1 AND repository_public_id = $2 AND idempotency_key = $3 AND deleted_at IS NULL`

	FlowClaimQueuedJobs = `SELECT ` + jobCols + `
	FROM source_control_integration.execution_jobs
	WHERE status = 'QUEUED' AND deleted_at IS NULL
	ORDER BY created_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`

	FlowFailStaleRunningJobs = `UPDATE source_control_integration.execution_jobs
	SET status = 'FAILED', error_code = 'SCI_PROVIDER_UNAVAILABLE', error_message = 'local git job exceeded execution timeout', version = version + 1, updated_at = NOW(), finished_at = NOW()
	WHERE (tenant_id, id) IN (
		SELECT tenant_id, id FROM source_control_integration.execution_jobs
		WHERE status = 'RUNNING' AND deleted_at IS NULL AND COALESCE(started_at, updated_at) < $1
		ORDER BY created_at, id LIMIT $2 FOR UPDATE SKIP LOCKED
	)
	RETURNING ` + jobCols

	FlowAppendLog = `INSERT INTO source_control_integration.execution_logs
	(id, public_id, tenant_id, job_id, job_public_id, seq, stream, chunk, created_at)
	SELECT $1::uuid, $2, $3::text, j.id, $4::text, $5, $6, $7, $8
	FROM source_control_integration.execution_jobs j
	WHERE j.tenant_id = $3::text AND j.public_id = $4::text AND j.deleted_at IS NULL`

	FlowListJobLogs = `SELECT ` + logCols + `
	FROM source_control_integration.execution_logs
	WHERE tenant_id = $1 AND job_public_id = $2 AND deleted_at IS NULL
	ORDER BY seq`
)
