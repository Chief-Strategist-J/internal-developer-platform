/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROBE REGION QUERIES (V.3 role 12, DAT-002.25)

 1. Role:
    - Tenant scoped statements of probe regions and their results.
 2. Invariants:
    - The hour and week medians come from successful results only. Zero inline comments below this header.
*/
package queries

const regionColumns = `public_id, code, label, lat, lon, endpoint_url, secret_ref, last_seen_at, version`

const (
	RegionList = `SELECT ` + regionColumns + ` FROM centralized_observability.probe_regions WHERE tenant_id = $1
	AND ($3 = '' OR code > (SELECT code FROM centralized_observability.probe_regions WHERE tenant_id = $1 AND public_id = $3))
	ORDER BY code LIMIT $2`
	RegionGet    = `SELECT ` + regionColumns + ` FROM centralized_observability.probe_regions WHERE tenant_id = $1 AND public_id = $2`
	RegionInsert = `INSERT INTO centralized_observability.probe_regions (tenant_id, id, public_id, code, label, lat, lon, endpoint_url, secret_ref)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	RegionDelete = `DELETE FROM centralized_observability.probe_regions WHERE tenant_id = $1 AND public_id = $2 AND version = $3`
	RegionSeen   = `UPDATE centralized_observability.probe_regions SET last_seen_at = $3 WHERE tenant_id = $1 AND public_id = $2`

	RegionResultInsert = `INSERT INTO centralized_observability.region_probe_results
	(tenant_id, region_id, check_id, checked_at, success, duration_seconds)
	VALUES ($1::varchar, (SELECT id FROM centralized_observability.probe_regions WHERE tenant_id = $1::varchar AND public_id = $2), $3, $4, $5, $6)`
	RegionResultPurge = `DELETE FROM centralized_observability.region_probe_results WHERE tenant_id = $1
	AND region_id = (SELECT id FROM centralized_observability.probe_regions WHERE tenant_id = $1 AND public_id = $2) AND checked_at < $3`

	RegionRollup = `SELECT g.public_id, g.code, g.label, g.lat, g.lon, g.last_seen_at,
	percentile_cont(0.5) WITHIN GROUP (ORDER BY r.duration_seconds) FILTER (WHERE r.checked_at >= $2) * 1000,
	percentile_cont(0.5) WITHIN GROUP (ORDER BY r.duration_seconds) * 1000,
	(SELECT MIN((o.body->>'periodSeconds')::int) FROM centralized_observability.operation_resources o
	  WHERE o.tenant_id = $1 AND o.kind = 'health_check' AND o.deleted_at IS NULL)
	FROM centralized_observability.probe_regions g
	LEFT JOIN centralized_observability.region_probe_results r
	  ON r.tenant_id = g.tenant_id AND r.region_id = g.id AND r.success AND r.checked_at >= $3
	WHERE g.tenant_id = $1
	GROUP BY g.id, g.public_id, g.code, g.label, g.lat, g.lon, g.last_seen_at
	ORDER BY g.code`
)
