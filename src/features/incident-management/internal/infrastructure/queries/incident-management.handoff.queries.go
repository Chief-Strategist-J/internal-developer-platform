/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT HANDOFF QUERIES (V.3 role 12, D-07)

 1. Role:
    - SQL for on-call handoffs and their notes.
 2. Invariants:
    - No SELECT *. Every query filters by tenant_id on top of RLS. Zero inline comments below this header.
*/
package queries

const handoffColumns = `id, tenant_id, from_user_id, to_user_id, state, version, created_at, accepted_at`

const handoffSelect = handoffColumns + `, escalated_at`

const (
	FlowSnapshotOpenIncidents = `SELECT id, title, severity, state
	FROM incident_management.incidents
	WHERE tenant_id = $1 AND state <> 'resolved' AND acknowledged_by IN ('', $2)
	ORDER BY severity, opened_at, id
	LIMIT $3`

	FlowInsertHandoff = `INSERT INTO incident_management.oncall_handoffs (` + handoffColumns + `)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	FlowInsertHandoffNote = `INSERT INTO incident_management.oncall_handoff_notes
	(tenant_id, handoff_id, position, incident_id, body, severity, incident_state, needs_confirmation, due_at)
	VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, $8, $9)`

	FlowGetHandoff = `SELECT ` + handoffSelect + `
	FROM incident_management.oncall_handoffs
	WHERE tenant_id = $1 AND id = $2`

	FlowLockHandoff = FlowGetHandoff + `
	FOR UPDATE`

	FlowListHandoffs = `SELECT ` + handoffSelect + `
	FROM incident_management.oncall_handoffs
	WHERE tenant_id = $1 AND ($2::timestamptz IS NULL OR (created_at, id) < ($2, $3))
	ORDER BY created_at DESC, id DESC
	LIMIT $4`

	FlowListHandoffNotes = `SELECT n.position, COALESCE(n.incident_id, ''), n.body, n.severity, n.incident_state, COALESCE(i.state, ''),
	n.needs_confirmation, n.due_at, n.read_back_at, n.owner_user_id, n.confirmed_at
	FROM incident_management.oncall_handoff_notes n
	LEFT JOIN incident_management.incidents i ON i.tenant_id = n.tenant_id AND i.id = n.incident_id
	WHERE n.tenant_id = $1 AND n.handoff_id = $2
	ORDER BY n.position`

	FlowUpdateHandoffNote = `UPDATE incident_management.oncall_handoff_notes
	SET read_back_at = $4, owner_user_id = $5, confirmed_at = $6
	WHERE tenant_id = $1 AND handoff_id = $2 AND position = $3`

	FlowUpdateHandoff = `UPDATE incident_management.oncall_handoffs
	SET state = $3, version = $4, accepted_at = $5
	WHERE tenant_id = $1 AND id = $2`

	FlowDueHandoffs = `SELECT h.tenant_id, h.id, s.notify_target
	FROM incident_management.oncall_handoffs h
	JOIN incident_management.oncall_handoff_settings s ON s.tenant_id = h.tenant_id
	WHERE h.state = 'submitted' AND h.escalated_at IS NULL
	AND h.created_at + make_interval(mins => s.grace_minutes) <= $1
	ORDER BY h.escalation_tried_at NULLS FIRST, h.created_at
	LIMIT $2`

	FlowMarkHandoffEscalation = `UPDATE incident_management.oncall_handoffs
	SET escalated_at = $3, escalation_tried_at = $4
	WHERE tenant_id = $1 AND id = $2`

	FlowGetHandoffSettings = `SELECT grace_minutes, notify_target, version
	FROM incident_management.oncall_handoff_settings
	WHERE tenant_id = $1`

	FlowInsertHandoffSettings = `INSERT INTO incident_management.oncall_handoff_settings
	(tenant_id, grace_minutes, notify_target, version, updated_by, updated_at)
	VALUES ($1, $2, $3, 1, $4, $5)
	ON CONFLICT (tenant_id) DO NOTHING
	RETURNING version`

	FlowUpdateHandoffSettings = `UPDATE incident_management.oncall_handoff_settings
	SET grace_minutes = $2, notify_target = $3, version = version + 1, updated_by = $4, updated_at = $5
	WHERE tenant_id = $1 AND version = $6
	RETURNING version`
)
