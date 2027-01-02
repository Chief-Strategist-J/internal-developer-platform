/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ON-CALL QUERIES (V.3 role 12, D-07)

 1. Role:
    - SQL of the on-call settings, shifts and paging counts.
 2. Invariants:
    - Every query filters by tenant_id on top of RLS; no SELECT *. Zero inline comments below this header.
*/
package queries

const (
	FlowGetOncallSettings = `SELECT provider, quiet_start, quiet_end, time_zone, secondary_delay_minutes, pagerduty_policy_id, pagerduty_token_ref, version, pagerduty_api_url
	FROM incident_management.oncall_settings
	WHERE tenant_id = $1`

	FlowInsertOncallSettings = `INSERT INTO incident_management.oncall_settings
	(tenant_id, provider, quiet_start, quiet_end, time_zone, secondary_delay_minutes, pagerduty_policy_id, pagerduty_token_ref, version, updated_by, updated_at, pagerduty_api_url)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, $9, $10, $11)
	ON CONFLICT (tenant_id) DO NOTHING
	RETURNING version`

	FlowUpdateOncallSettings = `UPDATE incident_management.oncall_settings
	SET provider = $2, quiet_start = $3, quiet_end = $4, time_zone = $5, secondary_delay_minutes = $6,
	pagerduty_policy_id = $7, pagerduty_token_ref = $8, updated_by = $9, updated_at = $10, pagerduty_api_url = $11, version = version + 1
	WHERE tenant_id = $1 AND version = $12
	RETURNING version`

	FlowListShifts = `SELECT id, user_id, role, starts_at, ends_at
	FROM incident_management.oncall_shifts
	WHERE tenant_id = $1 AND ends_at > $2
	AND ($4 = '' OR (starts_at, id) > (SELECT starts_at, id FROM incident_management.oncall_shifts WHERE tenant_id = $1 AND id::text = $4))
	ORDER BY starts_at, id
	LIMIT $3`

	FlowInsertShift = `INSERT INTO incident_management.oncall_shifts
	(tenant_id, id, user_id, role, starts_at, ends_at, created_by, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	FlowDeleteShift = `DELETE FROM incident_management.oncall_shifts
	WHERE tenant_id = $1 AND id = $2
	RETURNING id`

	FlowCountPages = `SELECT COUNT(*), COUNT(*) FILTER (WHERE CASE WHEN $3::time < $4::time
	THEN (occurred_at AT TIME ZONE $5)::time >= $3::time AND (occurred_at AT TIME ZONE $5)::time < $4::time
	ELSE (occurred_at AT TIME ZONE $5)::time >= $3::time OR (occurred_at AT TIME ZONE $5)::time < $4::time END)
	FROM incident_management.incident_timeline
	WHERE tenant_id = $1 AND kind = 'page' AND occurred_at >= $2`
)
