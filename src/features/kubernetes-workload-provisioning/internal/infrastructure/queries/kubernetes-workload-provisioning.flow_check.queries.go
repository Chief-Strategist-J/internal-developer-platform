/*
ALGORITHM & ARCHITECTURE BLUEPRINT: KUBERNETES-WORKLOAD-PROVISIONING FLOW CHECK QUERIES (DC-120)

 1. Role:
    - Declares read-only FLOW_CHECK_* invariant queries verifying cross-row and tenant_ref integrity.
 2. Invariants:
    - Returns violating rows using explicit schema-qualified columns (never COUNT(*) or SELECT *).
    - Zero inline comments below package declaration.
*/
package queries

const (
	FLOW_CHECK_KUBERNETES_WORKLOAD_PROVISIONING_OFFBOARDED_TENANT_ROWS = `SELECT t.tenant_id, t.id, t.created_at, t.updated_at, tr.status
	FROM kubernetes_workload_provisioning.docker_hosts t
	JOIN kubernetes_workload_provisioning.tenant_ref tr ON tr.tenant_id = t.tenant_id
	WHERE tr.status = 'OFFBOARDED'`
	FLOW_CHECK_KUBERNETES_WORKLOAD_PROVISIONING_TIMESTAMP_ORDER = `SELECT t.tenant_id, t.id, t.created_at, t.updated_at, t.created_at, t.updated_at
	FROM kubernetes_workload_provisioning.docker_hosts t
	WHERE t.updated_at < t.created_at`
	FLOW_CHECK_KUBERNETES_WORKLOAD_PROVISIONING_OUTBOX_STATE_DATA_DISAGREEMENT = `SELECT id, tenant_id, aggregate_id, event_type, occurred_at, published_at, attempts
	FROM kubernetes_workload_provisioning.cluster_outbox_events
	WHERE published_at IS NOT NULL AND published_at < occurred_at`
)
