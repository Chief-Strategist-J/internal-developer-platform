/*
ALGORITHM & ARCHITECTURE BLUEPRINT: NODE CAPACITY LIMIT QUERIES (V.3 role 12)

 1. Role:
    - SQL for capacity_limits; writes are compare-and-swap on version.
 2. Invariants:
    - Zero inline comments below this header.
*/
package queries

const (
	FLOW_SELECT_CAPACITY_LIMITS = `SELECT node_name, cpu_millis, version FROM kubernetes_workload_provisioning.capacity_limits
WHERE tenant_id = $1 AND cluster_id = $2 ORDER BY node_name`
	FLOW_INSERT_CAPACITY_LIMIT = `INSERT INTO kubernetes_workload_provisioning.capacity_limits (tenant_id, cluster_id, node_name, cpu_millis)
VALUES ($1, $2, $3, $4) ON CONFLICT (tenant_id, cluster_id, node_name) DO NOTHING RETURNING version`
	FLOW_UPDATE_CAPACITY_LIMIT = `UPDATE kubernetes_workload_provisioning.capacity_limits SET cpu_millis = $4, version = version + 1, updated_at = NOW()
WHERE tenant_id = $1 AND cluster_id = $2 AND node_name = $3 AND version = $5 RETURNING version`
	FLOW_DELETE_CAPACITY_LIMIT = `DELETE FROM kubernetes_workload_provisioning.capacity_limits
WHERE tenant_id = $1 AND cluster_id = $2 AND node_name = $3 AND version = $4`
)
