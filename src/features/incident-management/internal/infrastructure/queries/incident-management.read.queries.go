/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT READ QUERIES (V.3 role 12)

 1. Role:
    - One incident and its timeline for the operator reads.
 2. Invariants:
    - Every query is bound to the tenant; the timeline is ordered by time with the id as tie-breaker. Zero inline comments below this header.
*/
package queries

const (
	FlowSelectIncident = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents
	WHERE tenant_id = $1 AND id = $2`

	FlowListTimeline = `SELECT t.id, t.tenant_id, t.incident_id, t.kind, t.alert_key, t.detail, t.occurred_at,
	encode(sha256(convert_to(t.id, 'UTF8')), 'hex') AS tie
	FROM incident_management.incident_timeline t
	WHERE t.tenant_id = $1 AND t.incident_id = $2
	  AND ($3::timestamptz IS NULL OR (t.occurred_at, encode(sha256(convert_to(t.id, 'UTF8')), 'hex')) > ($3::timestamptz, $4))
	ORDER BY t.occurred_at, tie
	LIMIT $5`
)
