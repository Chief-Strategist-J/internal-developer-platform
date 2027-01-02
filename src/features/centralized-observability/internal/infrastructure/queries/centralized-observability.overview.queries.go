/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW QUERIES (V.3 role 12, DAT-002.25)

 1. Role:
    - Tenant scoped statements for saved views and the service rollup.
 2. Invariants:
    - A private view is visible to its owner only. Zero inline comments below this header.
*/
package queries

const savedViewColumns = `id::text, owner_id, name, scope, environment, cluster, service_ids, time_range, pinned_cards, version, created_at, updated_at`

const savedViewVisible = ` FROM centralized_observability.saved_views WHERE tenant_id = $1 AND (scope = 'tenant' OR owner_id = $2)`

const (
	SavedViewList = `SELECT ` + savedViewColumns + savedViewVisible + ` AND id::text > $3 ORDER BY id::text LIMIT $4`
	SavedViewGet  = `SELECT ` + savedViewColumns + savedViewVisible + ` AND id::text = $3`

	SavedViewInsert = `INSERT INTO centralized_observability.saved_views
	(tenant_id, id, owner_id, name, scope, environment, cluster, service_ids, time_range, pinned_cards)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	SavedViewUpdate = `UPDATE centralized_observability.saved_views SET name = $3, scope = $4, environment = $5, cluster = $6,
	service_ids = $7, time_range = $8, pinned_cards = $9, version = version + 1
	WHERE tenant_id = $1 AND id::text = $2 AND version = $10`
	SavedViewDelete = `DELETE FROM centralized_observability.saved_views WHERE tenant_id = $1 AND id::text = $2 AND version = $3`

	FleetCPU    = `100 * (1 - avg by (instance, zone) (rate(node_cpu_seconds_total{mode="idle"}[5m])))`
	FleetMemory = `100 * (1 - avg by (instance) (avg_over_time(node_memory_MemAvailable_bytes[5m]) / node_memory_MemTotal_bytes))`

	ServiceRollup = `SELECT r.body->>'serviceName', COUNT(h.id), COUNT(h.id) FILTER (WHERE NOT h.success),
	percentile_cont(0.95) WITHIN GROUP (ORDER BY h.duration_seconds) * 1000, MAX(h.checked_at),
	MIN((r.body->>'periodSeconds')::int), MIN(NULLIF((r.body->>'degradedLatencyMs')::int, 0)),
	COALESCE(bool_or((r.status->>'consecutiveFailures')::int >= (r.body->>'failureThreshold')::int), false)
	FROM centralized_observability.operation_resources r
	LEFT JOIN centralized_observability.health_check_results h
	  ON h.tenant_id = r.tenant_id AND h.check_id = r.id AND h.checked_at >= $2
	WHERE r.tenant_id = $1 AND r.kind = 'health_check' AND r.deleted_at IS NULL AND COALESCE(r.body->>'serviceName', '') <> ''
	GROUP BY 1`
)
