// Package queries declares named parameterized SQL queries for workload persistence.
//
// Architectural Blueprint:
// - Step 12 Queries: Dedicated FLOW_* SQL constants ensuring zero inline raw SQL in repositories or services.
package queries

const (
	FLOW_INSERT_WORKLOAD_PROVISION = `
		INSERT INTO kubernetes_workload_provisioning.workload_provisions (
			id, public_id, tenant_id, source, external_id, correlation_id,
			spec_hash, approved_spec_hash, approver_role,
			image_pull_policy, breakglass_justification,
			service_id, namespace, workload_name,
			cpu_request, cpu_limit, memory_request, memory_limit,
			replicas, strategy, status,
			enable_data_access_logs, audit_destination_bucket, audit_retention_days, audit_locked_retention,
			on_call_pager, runbook_url, incident_tier,
			idempotency_key, version, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32)
	`

	FLOW_SELECT_WORKLOAD_BY_ID = `
		SELECT id, public_id, tenant_id, source, external_id, correlation_id,
		       spec_hash, approved_spec_hash, approver_role,
		       image_pull_policy, breakglass_justification,
		       service_id, namespace, workload_name,
		       cpu_request, cpu_limit, memory_request, memory_limit,
		       replicas, strategy, status,
		       enable_data_access_logs, audit_destination_bucket, audit_retention_days, audit_locked_retention,
		       on_call_pager, runbook_url, incident_tier,
		       idempotency_key, version, created_at, updated_at
		FROM kubernetes_workload_provisioning.workload_provisions
		WHERE tenant_id = $1 AND id = $2
	`

	FLOW_SELECT_WORKLOAD_BY_IDEMPOTENCY = `
		SELECT id, public_id, tenant_id, source, external_id, correlation_id,
		       spec_hash, approved_spec_hash, approver_role,
		       image_pull_policy, breakglass_justification,
		       service_id, namespace, workload_name,
		       cpu_request, cpu_limit, memory_request, memory_limit,
		       replicas, strategy, status,
		       enable_data_access_logs, audit_destination_bucket, audit_retention_days, audit_locked_retention,
		       on_call_pager, runbook_url, incident_tier,
		       idempotency_key, version, created_at, updated_at
		FROM kubernetes_workload_provisioning.workload_provisions
		WHERE tenant_id = $1 AND idempotency_key = $2
	`

	FLOW_LIST_WORKLOAD_PROVISIONS = `
		SELECT id, public_id, tenant_id, source, external_id, correlation_id,
		       spec_hash, approved_spec_hash, approver_role,
		       image_pull_policy, breakglass_justification,
		       service_id, namespace, workload_name,
		       cpu_request, cpu_limit, memory_request, memory_limit,
		       replicas, strategy, status,
		       enable_data_access_logs, audit_destination_bucket, audit_retention_days, audit_locked_retention,
		       on_call_pager, runbook_url, incident_tier,
		       idempotency_key, version, created_at, updated_at
		FROM kubernetes_workload_provisioning.workload_provisions
		WHERE tenant_id = $1
		  AND ($4 = '' OR (created_at, id) < (SELECT created_at, id FROM kubernetes_workload_provisioning.workload_provisions WHERE tenant_id = $1 AND id = $4))
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`

	FLOW_UPDATE_WORKLOAD_PROVISION = `
		UPDATE kubernetes_workload_provisioning.workload_provisions
		SET status = $1, version = version + 1, updated_at = $2
		WHERE tenant_id = $3 AND id = $4 AND version = $5
	`

	FLOW_INSERT_INCIDENT_TIMELINE_EVENT = `
		INSERT INTO kubernetes_workload_provisioning.incident_timeline_events (
			id, tenant_id, workload_id, event_type, description, actor, metadata, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	FLOW_LIST_INCIDENT_TIMELINE_EVENTS = `
		SELECT id, tenant_id, workload_id, event_type, description, actor, metadata, created_at
		FROM kubernetes_workload_provisioning.incident_timeline_events
		WHERE tenant_id = $1 AND ($2 = '' OR workload_id = $2)
		  AND ($4 = '' OR (created_at, id) < (SELECT created_at, id FROM kubernetes_workload_provisioning.incident_timeline_events WHERE tenant_id = $1 AND id = $4))
		ORDER BY created_at DESC, id DESC
		LIMIT $3
	`

	FLOW_SELECT_CLUSTER_METADATA = `
		SELECT owner_id, cluster_id, display_name, description, environment, labels, annotations, version, deleted, updated_at
		FROM kubernetes_workload_provisioning.cluster_metadata
		WHERE owner_id = $1 AND cluster_id = $2
	`

	FLOW_UPSERT_CLUSTER_METADATA = `
		INSERT INTO kubernetes_workload_provisioning.cluster_metadata AS cm (
			owner_id, cluster_id, display_name, description, environment, labels, annotations, version, deleted, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9, $10)
		ON CONFLICT (owner_id, cluster_id) DO UPDATE SET
			display_name = EXCLUDED.display_name, description = EXCLUDED.description,
			environment = EXCLUDED.environment, labels = EXCLUDED.labels, annotations = EXCLUDED.annotations,
			version = EXCLUDED.version, deleted = EXCLUDED.deleted, updated_at = EXCLUDED.updated_at
		WHERE cm.version = $11
		RETURNING owner_id, cluster_id, display_name, description, environment, labels, annotations, version, deleted, updated_at
	`

	FLOW_INSERT_CLUSTER_OUTBOX_EVENT = `
		INSERT INTO kubernetes_workload_provisioning.cluster_outbox_events (
			tenant_id, id, aggregate_type, aggregate_id, event_type, payload_json, occurred_at
		) VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
		ON CONFLICT (tenant_id, id) DO NOTHING
	`

	ClusterRelayReadScope   = `SET LOCAL ROLE cdc_kubernetes_workload_provisioning`
	ClusterRelayResetScope  = `RESET ROLE`
	ClusterRelayTenantScope = `SELECT set_config('role', 'svc_workload_provisioning', true), set_config('app.current_tenant_id', $1, true)`
	ClusterRelaySelect      = `SELECT id, tenant_id, event_type, aggregate_type || '/' || aggregate_id, (payload_json - 'trace_carrier')::text, occurred_at, payload_json->'trace_carrier'
	FROM kubernetes_workload_provisioning.cluster_outbox_events
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	ClusterRelayMark = `UPDATE kubernetes_workload_provisioning.cluster_outbox_events SET published_at = now() WHERE tenant_id = $1 AND id = $2`

	ClusterRelayFail = `UPDATE kubernetes_workload_provisioning.cluster_outbox_events SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2 RETURNING attempts`
)
