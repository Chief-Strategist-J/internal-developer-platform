/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING SQL QUERIES (V.3 role 12, Invariant D)

 1. Role:
    - Centralizes named, parameterized PostgreSQL queries for ledger, reservation, approval, and governance adapters.
 2. Invariants:
    - Zero execution logic, zero inline comments below this header.
*/
package queries

const (
	UpsertProvisioningIntentSQL = `
		INSERT INTO self_service_provisioning.provisioning_intents (
			id, public_id, tenant_id, resource_kind, target_id, attempt, status, outcome_id, error_message
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			attempt = EXCLUDED.attempt,
			status = EXCLUDED.status,
			updated_at = NOW()
		WHERE self_service_provisioning.provisioning_intents.tenant_id = EXCLUDED.tenant_id
	`

	UpdateProvisioningOutcomeFencedSQL = `
		UPDATE self_service_provisioning.provisioning_intents
		SET status = $3, outcome_id = $4, error_message = $5, version = version + 1, updated_at = NOW()
		WHERE id = $1 AND attempt = $2
	`

	ListProvisioningIntentsByTenantSQL = `
		SELECT id, public_id, tenant_id, resource_kind, target_id, attempt, status, outcome_id, error_message
		FROM self_service_provisioning.provisioning_intents
		WHERE tenant_id = $1
		ORDER BY created_at DESC, id
		LIMIT $2
	`

	ExpireStaleReservationsSQL = `
		UPDATE self_service_provisioning.provisioning_reservations
		SET status = 'EXPIRED', updated_at = NOW()
		WHERE status = 'RESERVED' AND expires_at <= NOW()
	`

	SelectTenantCapacityCeilingSQL = `
		SELECT max_quota_units, max_ip_cidr_blocks, max_cluster_ip_util_pct
		FROM self_service_provisioning.tenant_capacity_ceilings
		WHERE tenant_id = $1
	`

	SumTenantActiveReservationsSQL = `
		SELECT COALESCE(SUM(quota_units), 0), COALESCE(SUM(ip_cidr_blocks), 0)
		FROM self_service_provisioning.provisioning_reservations
		WHERE tenant_id = $1 AND status IN ('RESERVED', 'COMMITTED')
	`

	InsertProvisioningReservationSQL = `
		INSERT INTO self_service_provisioning.provisioning_reservations (
			id, public_id, tenant_id, resource_kind, normalized_name, quota_units, ip_cidr_blocks, status, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 'RESERVED', $8)
	`

	CommitProvisioningReservationSQL = `
		UPDATE self_service_provisioning.provisioning_reservations
		SET status = 'COMMITTED', updated_at = NOW()
		WHERE id = $1 AND status = 'RESERVED'
	`

	ReleaseProvisioningReservationSQL = `
		UPDATE self_service_provisioning.provisioning_reservations
		SET status = 'RELEASED', updated_at = NOW()
		WHERE id = $1 AND status = 'RESERVED'
	`

	UpsertTenantCapacityCeilingSQL = `
		INSERT INTO self_service_provisioning.tenant_capacity_ceilings (
			tenant_id, max_quota_units, max_ip_cidr_blocks, max_cluster_ip_util_pct
		) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id) DO UPDATE SET
			max_quota_units = EXCLUDED.max_quota_units,
			max_ip_cidr_blocks = EXCLUDED.max_ip_cidr_blocks,
			max_cluster_ip_util_pct = EXCLUDED.max_cluster_ip_util_pct,
			updated_at = NOW()
	`

	InsertProvisioningApprovalSQL = `
		INSERT INTO self_service_provisioning.provisioning_approvals (
			id, public_id, tenant_id, requester_id, approver_id, plan_hash, template_sha, policy_sha, budget_units, status, expires_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`

	SelectApprovalForUpdateSQL = `
		SELECT id, public_id, tenant_id, requester_id, approver_id, plan_hash, template_sha, policy_sha, budget_units, status, expires_at
		FROM self_service_provisioning.provisioning_approvals
		WHERE id = $1
		FOR UPDATE
	`

	SumConsumedApprovalBudget30dSQL = `
		SELECT COALESCE(SUM(budget_units), 0)
		FROM self_service_provisioning.provisioning_approvals
		WHERE tenant_id = $1 AND status = 'CONSUMED' AND created_at >= NOW() - INTERVAL '30 days'
	`

	ConsumeProvisioningApprovalSQL = `
		UPDATE self_service_provisioning.provisioning_approvals
		SET status = 'CONSUMED', updated_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND status = 'APPROVED'
	`

	UpdateIntentOperationIDSQL = `
		UPDATE self_service_provisioning.provisioning_intents
		SET operation_id = $2, updated_at = NOW()
		WHERE id = $1
	`

	InsertRetentionDecisionSQL = `
		INSERT INTO self_service_provisioning.retention_decisions (
			id, tenant_id, resource_id, resource_class, decision, decided_by
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING
	`

	CountRetentionDecisionSQL = `
		SELECT COUNT(1)
		FROM self_service_provisioning.retention_decisions
		WHERE tenant_id = $1 AND resource_id = $2
	`

	UpsertDNSCooldownSQL = `
		INSERT INTO self_service_provisioning.dns_cooldowns (dns_name, tenant_id, cooldown_until)
		VALUES ($1, $2, $3)
		ON CONFLICT (dns_name) DO UPDATE SET cooldown_until = EXCLUDED.cooldown_until, released_at = NOW()
	`

	CountActiveDNSCooldownSQL = `
		SELECT COUNT(1)
		FROM self_service_provisioning.dns_cooldowns
		WHERE dns_name = $1 AND cooldown_until > NOW()
	`

	AcquireSagaLockSQL = `
		INSERT INTO self_service_provisioning.saga_locks (service_key, tenant_id, active_operation, state)
		VALUES ($1, $2, $3, 'RUNNING')
		ON CONFLICT (service_key) DO UPDATE SET
			active_operation = EXCLUDED.active_operation,
			state = 'RUNNING',
			updated_at = NOW()
		WHERE self_service_provisioning.saga_locks.state = 'COMPLETED'
			AND self_service_provisioning.saga_locks.tenant_id = EXCLUDED.tenant_id
	`

	ReleaseSagaLockSQL = `
		UPDATE self_service_provisioning.saga_locks
		SET state = $2, updated_at = NOW()
		WHERE service_key = $1
	`

	SweepUntrackedIntentsSQL = `
		SELECT id FROM self_service_provisioning.provisioning_intents
		WHERE status = 'PENDING' AND outcome_id = ''
	`

	SweepDuplicateReadyTargetsSQL = `
		SELECT target_id FROM self_service_provisioning.provisioning_intents
		WHERE status = 'READY'
		GROUP BY resource_kind, target_id
		HAVING COUNT(1) > 1
	`

	InsertRegisteredClusterSQL = `
		INSERT INTO self_service_provisioning.registered_clusters (
			cluster_id, project_id, spec_json, status, posture_json, version, created_at, updated_at
		) VALUES ($1, $2, $3::jsonb, $4, $5::jsonb, $6, $7, $8)
		ON CONFLICT (cluster_id) DO UPDATE SET
			spec_json = EXCLUDED.spec_json, status = EXCLUDED.status, posture_json = EXCLUDED.posture_json,
			version = EXCLUDED.version, updated_at = EXCLUDED.updated_at
		WHERE self_service_provisioning.registered_clusters.project_id = EXCLUDED.project_id
			AND self_service_provisioning.registered_clusters.unregistered_at IS NULL
	`

	SelectRegisteredClusterSQL = `
		SELECT project_id, spec_json, status, posture_json, version, created_at, updated_at
		FROM self_service_provisioning.registered_clusters
		WHERE cluster_id = $1 AND unregistered_at IS NULL AND (project_id = $2 OR $3::boolean)
	`

	UnregisterRegisteredClusterSQL = `
		UPDATE self_service_provisioning.registered_clusters
		SET unregistered_at = NOW(), updated_at = NOW()
		WHERE cluster_id = $1 AND unregistered_at IS NULL AND (project_id = $2 OR $3::boolean)
	`

	UpsertGCPConnectionSQL = `
		INSERT INTO self_service_provisioning.gcp_connections (
			tenant_id, project_id, api_base_url, credential_ref, poll_interval_seconds, operation_timeout_seconds
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id) DO UPDATE SET
			project_id = EXCLUDED.project_id, api_base_url = EXCLUDED.api_base_url, credential_ref = EXCLUDED.credential_ref,
			poll_interval_seconds = EXCLUDED.poll_interval_seconds, operation_timeout_seconds = EXCLUDED.operation_timeout_seconds,
			updated_at = NOW(), version = gcp_connections.version + 1
		WHERE self_service_provisioning.gcp_connections.version = $7
		RETURNING project_id, api_base_url, credential_ref, poll_interval_seconds, operation_timeout_seconds, created_at, updated_at, version
	`

	SelectGCPConnectionSQL = `
		SELECT project_id, api_base_url, credential_ref, poll_interval_seconds, operation_timeout_seconds, created_at, updated_at, version
		FROM self_service_provisioning.gcp_connections
		WHERE tenant_id = $1
	`

	InsertClusterOutboxSQL = `
		INSERT INTO self_service_provisioning.outbox (tenant_id, id, aggregate_id, event_type, payload, occurred_at)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
	`

	ClusterRelayReadScope   = `SET LOCAL ROLE cdc_self_service_provisioning`
	ClusterRelayResetScope  = `RESET ROLE`
	ClusterRelayTenantScope = `SELECT set_config('role', 'svc_self_service_provisioning', true), set_config('app.current_tenant_id', $1, true)`
	ClusterRelaySelect      = `SELECT id, tenant_id, event_type, 'cluster/' || aggregate_id, payload::text, occurred_at, headers::text
	FROM self_service_provisioning.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	ClusterRelayMark = `UPDATE self_service_provisioning.outbox SET published_at = now() WHERE tenant_id = $1 AND id = $2`

	ClusterRelayFail = `UPDATE self_service_provisioning.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2 RETURNING attempts`
)
