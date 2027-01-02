/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY OPERATIONS SQL (V.3 role 12)

 1. Role:
    - Statements for operation resources and health check results.
 2. Invariants:
    - Every tenant statement is bound to the tenant and row level security enforces the same. Zero inline comments below this header.
*/
package queries

const resourceColumns = `tenant_id, id::text, kind, body, status, version, created_at, updated_at`

const (
	ResourceList = `SELECT ` + resourceColumns + ` FROM centralized_observability.operation_resources
	WHERE tenant_id = $1 AND kind = $2 AND deleted_at IS NULL AND id::text > $3
	AND (NOT $5 OR jsonb_array_length(COALESCE(NULLIF(status->'findings', 'null'::jsonb), '[]'::jsonb)) > 0)
	ORDER BY id LIMIT $4`
	ResourceGet = `SELECT ` + resourceColumns + ` FROM centralized_observability.operation_resources
	WHERE tenant_id = $1 AND kind = $2 AND id::text = $3 AND deleted_at IS NULL`
	ResourceInsert = `INSERT INTO centralized_observability.operation_resources (tenant_id, id, kind, body, status, next_run_at)
	VALUES ($1, $2, $3, $4::jsonb, $5::jsonb, $6)`
	ResourceUpdate = `UPDATE centralized_observability.operation_resources SET body = $3::jsonb, version = version + 1, updated_at = NOW()
	WHERE tenant_id = $1 AND id::text = $2 AND version = $4 AND deleted_at IS NULL`
	ResourceDelete = `UPDATE centralized_observability.operation_resources SET deleted_at = NOW(), next_run_at = NULL, version = version + 1, updated_at = NOW()
	WHERE tenant_id = $1 AND kind = $2 AND id::text = $3 AND version = $4 AND deleted_at IS NULL`
	ResourceSetStatus = `UPDATE centralized_observability.operation_resources
	SET status = $3::jsonb, next_run_at = CASE WHEN $4 THEN NULL ELSE next_run_at END
	WHERE tenant_id = $1 AND id::text = $2 AND deleted_at IS NULL`
	ResourceClaim = `UPDATE centralized_observability.operation_resources
	SET next_run_at = $1::timestamptz + make_interval(secs => COALESCE((body->>'periodSeconds')::int, $2))
	WHERE (tenant_id, id) IN (SELECT tenant_id, id FROM centralized_observability.operation_resources
		WHERE next_run_at <= $1 AND deleted_at IS NULL ORDER BY next_run_at LIMIT $3 FOR UPDATE SKIP LOCKED)
	RETURNING ` + resourceColumns
	ResourceKnown = `SELECT id::text FROM centralized_observability.operation_resources
	WHERE (tenant_id, id) IN (SELECT * FROM unnest($1::text[], $2::uuid[]))`
	CheckResultInsert = `INSERT INTO centralized_observability.health_check_results (tenant_id, check_id, id, checked_at, success, duration_seconds)
	VALUES ($1, $2, $3, $4, $5, $6)`
	CheckResultPrune = `DELETE FROM centralized_observability.health_check_results WHERE tenant_id = $1 AND check_id = $2 AND checked_at < $3`
	CheckResultList  = `SELECT id::text, checked_at, success, duration_seconds FROM centralized_observability.health_check_results
	WHERE tenant_id = $1 AND check_id::text = $2 AND ($3 = '' OR id::text < $3) ORDER BY id DESC LIMIT $4`
)
