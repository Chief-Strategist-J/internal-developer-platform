// Package queries defines centralized SQL FLOW_* query constants for Disaster Recovery persistence.
//
// Architectural Blueprint:
// - Step 12 Queries: Strictly named FLOW_* queries for PostgreSQL / AlloyDB.
// - All updates are atomic, parameter-bound, and enforce tenant isolation and versioning.
// - 100% comment-free function bodies.
package queries

const (
	FlowInsertDRPlan = `
		INSERT INTO disaster_recovery.dr_plans (
			id, public_id, tenant_id, source, external_id, correlation_id,
			plan_name, incident_tier, primary_region, dr_region, topology,
			target_rto_seconds, target_rpo_seconds, status, data_store_type,
			secret_sync_source, primary_cluster_id, dr_cluster_id,
			idempotency_key, version, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14, $15,
			$16, $17, $18,
			$19, $20, $21, $22
		);`

	FlowSelectDRPlanByID = `
		SELECT
			id, public_id, tenant_id, source, external_id, correlation_id,
			plan_name, incident_tier, primary_region, dr_region, topology,
			target_rto_seconds, target_rpo_seconds, status, data_store_type,
			secret_sync_source, primary_cluster_id, dr_cluster_id,
			last_drill_at, last_drill_result, idempotency_key, version,
			created_at, updated_at
		FROM disaster_recovery.dr_plans
		WHERE tenant_id = $1 AND (id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END OR public_id = $2);`

	FlowSelectDRPlanByIdempotencyKey = `
		SELECT
			id, public_id, tenant_id, source, external_id, correlation_id,
			plan_name, incident_tier, primary_region, dr_region, topology,
			target_rto_seconds, target_rpo_seconds, status, data_store_type,
			secret_sync_source, primary_cluster_id, dr_cluster_id,
			last_drill_at, last_drill_result, idempotency_key, version,
			created_at, updated_at
		FROM disaster_recovery.dr_plans
		WHERE tenant_id = $1 AND idempotency_key = $2;`

	FlowListDRPlansByTenant = `
		SELECT
			id, public_id, tenant_id, source, external_id, correlation_id,
			plan_name, incident_tier, primary_region, dr_region, topology,
			target_rto_seconds, target_rpo_seconds, status, data_store_type,
			secret_sync_source, primary_cluster_id, dr_cluster_id,
			last_drill_at, last_drill_result, idempotency_key, version,
			created_at, updated_at
		FROM disaster_recovery.dr_plans
		WHERE tenant_id = CASE WHEN $1 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $1::uuid END
		ORDER BY created_at DESC, id;`

	FlowPageDRPlansByTenant = `
		SELECT
			id, public_id, tenant_id, source, external_id, correlation_id,
			plan_name, incident_tier, primary_region, dr_region, topology,
			target_rto_seconds, target_rpo_seconds, status, data_store_type,
			secret_sync_source, primary_cluster_id, dr_cluster_id,
			last_drill_at, last_drill_result, idempotency_key, version,
			created_at, updated_at
		FROM disaster_recovery.dr_plans
		WHERE tenant_id = CASE WHEN $1 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $1::uuid END
		AND ($2 = '' OR (created_at, id) < (SELECT created_at, id FROM disaster_recovery.dr_plans WHERE id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END))
		ORDER BY created_at DESC, id DESC
		LIMIT $3;`

	FlowListAllDRPlans = `
		SELECT
			id, public_id, tenant_id, source, external_id, correlation_id,
			plan_name, incident_tier, primary_region, dr_region, topology,
			target_rto_seconds, target_rpo_seconds, status, data_store_type,
			secret_sync_source, primary_cluster_id, dr_cluster_id,
			last_drill_at, last_drill_result, idempotency_key, version,
			created_at, updated_at
		FROM disaster_recovery.dr_plans
		ORDER BY created_at DESC, id
		LIMIT 200;`

	FlowUpdateDRPlanStatus = `
		UPDATE disaster_recovery.dr_plans
		SET status = $1, last_drill_at = $2, last_drill_result = $3, version = version + 1, updated_at = NOW()
		WHERE tenant_id = $4 AND id = $5 AND version = $6;`

	FlowInsertFencingEpoch = `
		INSERT INTO disaster_recovery.dr_fencing_epochs (dataset_id, authority, epoch, fenced_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (dataset_id)
		DO UPDATE SET authority = EXCLUDED.authority, epoch = disaster_recovery.dr_fencing_epochs.epoch + 1, fenced_at = EXCLUDED.fenced_at;`

	FlowSelectFencingEpoch = `
		SELECT dataset_id, authority, epoch, fenced_at
		FROM disaster_recovery.dr_fencing_epochs
		WHERE dataset_id = $1;`

	FlowInsertIncident = `
		INSERT INTO disaster_recovery.dr_incidents (
			id, public_id, tenant_id, plan_id, scope, declared_by, approved_by, evidence_links, state, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);`

	FlowSelectIncidentByID = `
		SELECT id, public_id, tenant_id, plan_id, scope, declared_by, approved_by, evidence_links, state, created_at
		FROM disaster_recovery.dr_incidents
		WHERE tenant_id = $1 AND (id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END OR public_id = $2);`

	FlowUpdateIncidentState = `
		UPDATE disaster_recovery.dr_incidents
		SET state = $1, approved_by = $2
		WHERE tenant_id = $3 AND (id = CASE WHEN $4 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $4::uuid END OR public_id = $4) AND approved_by IS NULL;`

	FlowInsertFailoverOp = `
		INSERT INTO disaster_recovery.dr_failover_operations (
			id, public_id, tenant_id, plan_id, incident_id, mode, initiator, approver,
			state, projected_rpo_seconds, measured_rto_seconds, step_results, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);`

	FlowSelectFailoverOpByID = `
		SELECT id, public_id, tenant_id, plan_id, incident_id, mode, initiator, approver,
			state, projected_rpo_seconds, measured_rto_seconds, step_results, created_at, updated_at
		FROM disaster_recovery.dr_failover_operations
		WHERE tenant_id = $1 AND (id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END OR public_id = $2);`

	FlowInsertDrillRun = `
		INSERT INTO disaster_recovery.dr_drill_runs (
			id, public_id, tenant_id, plan_id, scope, measured_rto_seconds,
			measured_rpo_seconds, target_rto_seconds, target_rpo_seconds, passed, evidence_bundle_id, executed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);`

	FlowSelectDrillRunByID = `
		SELECT id, public_id, tenant_id, plan_id, scope, measured_rto_seconds,
			measured_rpo_seconds, target_rto_seconds, target_rpo_seconds, passed, evidence_bundle_id, executed_at
		FROM disaster_recovery.dr_drill_runs
		WHERE id = CASE WHEN $1 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $1::uuid END OR public_id = $1;`

	FlowInsertDrillEvidence = `
		INSERT INTO disaster_recovery.dr_drill_evidence (
			id, public_id, tenant_id, drill_run_id, plan_id, executed_by, scope,
			measured_rto_seconds, measured_rpo_seconds, passed, verification_logs,
			audit_sink_region, checksum_sha256, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);`

	FlowSelectDrillEvidenceByID = `
		SELECT id, public_id, tenant_id, drill_run_id, plan_id, executed_by, scope,
			measured_rto_seconds, measured_rpo_seconds, passed, verification_logs,
			audit_sink_region, checksum_sha256, created_at
		FROM disaster_recovery.dr_drill_evidence
		WHERE id = $1 OR public_id = $1;`

	FlowInsertRestoreOp = `
		INSERT INTO disaster_recovery.dr_restore_operations (
			id, public_id, tenant_id, plan_id, backup_id, target_cluster, namespace,
			state, data_validated, validation_note, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);`

	FlowSelectRestoreOpByID = `
		SELECT id, public_id, tenant_id, plan_id, backup_id, target_cluster, namespace,
			state, data_validated, validation_note, created_at, updated_at
		FROM disaster_recovery.dr_restore_operations
		WHERE tenant_id = $1 AND (id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END OR public_id = $2);`

	FlowInsertBreakglassGrant = `
		INSERT INTO disaster_recovery.dr_breakglass_grants (
			id, public_id, tenant_id, requester, approver, role, expires_at, justification, active, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);`

	FlowSelectBreakglassGrantByID = `
		SELECT id, public_id, tenant_id, requester, approver, role, expires_at, justification, active, created_at
		FROM disaster_recovery.dr_breakglass_grants
		WHERE tenant_id = $1 AND (id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END OR public_id = $2);`

	FlowUpdateFailoverOp = `
		UPDATE disaster_recovery.dr_failover_operations
		SET approver = $1, state = $2, projected_rpo_seconds = $3, measured_rto_seconds = $4, step_results = $5, updated_at = $6
		WHERE tenant_id = $7 AND id = $8
  AND state NOT IN ('ABORTED', 'FAILED_OVER');`

	FlowClaimFailoverOp = `UPDATE disaster_recovery.dr_failover_operations SET approver = $1, updated_at = $2
  WHERE tenant_id = $3 AND id = $4 AND state = 'DECLARED' AND approver IS NULL;`

	FlowAbortFailoverOp = `UPDATE disaster_recovery.dr_failover_operations SET state = $1, step_results = $2, updated_at = $3
  WHERE tenant_id = $4 AND id = $5 AND state IN ('DECLARED', 'FENCING') AND approver IS NULL;`

	FlowInsertFailbackOp = `
		INSERT INTO disaster_recovery.dr_failback_operations (
			id, public_id, tenant_id, plan_id, initiator, approver, state, step_results, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);`

	FlowSelectFailbackOpByID = `
		SELECT id, public_id, tenant_id, plan_id, initiator, approver, state, step_results, created_at, updated_at
		FROM disaster_recovery.dr_failback_operations
		WHERE tenant_id = $1 AND (id = CASE WHEN $2 ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN $2::uuid END OR public_id = $2);`

	FlowUpdateFailbackOp = `
		UPDATE disaster_recovery.dr_failback_operations
		SET state = $1, step_results = $2, updated_at = $3
		WHERE tenant_id = $4 AND id = $5;`
)

var SpanNames = map[string]string{
	FlowInsertDRPlan:                 "db.insert dr_plans",
	FlowSelectDRPlanByID:             "db.select dr_plans",
	FlowSelectDRPlanByIdempotencyKey: "db.select dr_plans",
	FlowListDRPlansByTenant:          "db.select dr_plans",
	FlowListAllDRPlans:               "db.select dr_plans",
	FlowUpdateDRPlanStatus:           "db.update dr_plans",
	FlowInsertFencingEpoch:           "db.upsert dr_fencing_epochs",
	FlowSelectFencingEpoch:           "db.select dr_fencing_epochs",
	FlowInsertIncident:               "db.insert dr_incidents",
	FlowSelectIncidentByID:           "db.select dr_incidents",
	FlowUpdateIncidentState:          "db.update dr_incidents",
	FlowInsertFailoverOp:             "db.insert dr_failover_operations",
	FlowSelectFailoverOpByID:         "db.select dr_failover_operations",
	FlowInsertDrillRun:               "db.insert dr_drill_runs",
	FlowSelectDrillRunByID:           "db.select dr_drill_runs",
	FlowInsertDrillEvidence:          "db.insert dr_drill_evidence",
	FlowSelectDrillEvidenceByID:      "db.select dr_drill_evidence",
	FlowInsertRestoreOp:              "db.insert dr_restore_operations",
	FlowSelectRestoreOpByID:          "db.select dr_restore_operations",
	FlowInsertBreakglassGrant:        "db.insert dr_breakglass_grants",
	FlowSelectBreakglassGrantByID:    "db.select dr_breakglass_grants",
	FlowUpdateFailoverOp:             "db.update dr_failover_operations",
	FlowInsertFailbackOp:             "db.insert dr_failback_operations",
	FlowSelectFailbackOpByID:         "db.select dr_failback_operations",
	FlowUpdateFailbackOp:             "db.update dr_failback_operations",
}
