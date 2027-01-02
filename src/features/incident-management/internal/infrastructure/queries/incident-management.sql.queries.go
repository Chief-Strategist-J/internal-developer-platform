/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT SQL QUERIES (V.3 role 12, D-07)

 1. Role:
    - The only place SQL text lives. All tables are schema-qualified.
 2. Invariants:
    - No SELECT *. Every tenant query filters by tenant_id on top of RLS.
    - Zero inline comments below this header.
*/
package queries

const incidentColumns = `id, tenant_id, fingerprint, service, cluster, environment, title, severity, state, tier, attempts, version,
	next_escalation_at, opened_at, last_alert_at, acknowledged_at, acknowledged_by, resolved_at, resolved_by,
	postmortem_review_due_at, postmortem_actions_due_at, source, commander_user_id`

const (
	FlowSaveDelivery = `INSERT INTO incident_management.webhook_inbox AS i
	(tenant_id, id, body, received_at)
	VALUES ($1, $2, $3, $4)
	ON CONFLICT (tenant_id, id) DO UPDATE SET received_at = EXCLUDED.received_at, processed_at = NULL, attempts = 0
	WHERE i.processed_at < $5`

	FlowPendingDeliveries = `SELECT tenant_id, id, body, received_at
	FROM incident_management.webhook_inbox
	WHERE processed_at IS NULL AND attempts < $1
	ORDER BY received_at
	LIMIT $2`

	FlowLockDelivery = `SELECT tenant_id, id, body, received_at
	FROM incident_management.webhook_inbox
	WHERE tenant_id = $1 AND id = $2 AND processed_at IS NULL
	FOR UPDATE SKIP LOCKED`

	FlowMarkProcessed = `UPDATE incident_management.webhook_inbox
	SET processed_at = $3
	WHERE tenant_id = $1 AND id = $2`

	FlowMarkFailed = `UPDATE incident_management.webhook_inbox
	SET attempts = attempts + 1
	WHERE tenant_id = $1 AND id = $2`

	FlowLockFingerprint = `SELECT pg_advisory_xact_lock(hashtextextended($1 || chr(31) || $2, 0))`

	FlowFindOpen = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents i
	WHERE i.tenant_id = $1 AND i.fingerprint = $2 AND i.state <> 'resolved'
	AND (i.last_alert_at >= $3 OR EXISTS (SELECT 1 FROM incident_management.incident_timeline t
		WHERE t.tenant_id = i.tenant_id AND t.incident_id = i.id AND t.alert_key = ANY($4)))
	ORDER BY i.opened_at DESC
	LIMIT 1
	FOR UPDATE`

	FlowInsertIncident = `INSERT INTO incident_management.incidents (` + incidentColumns + `)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, COALESCE(NULLIF($22, ''), 'alertmanager'), $23)`

	FlowLockIncident = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents
	WHERE tenant_id = $1 AND id = $2
	FOR UPDATE`

	FlowUpdateIncident = `UPDATE incident_management.incidents
	SET severity = $3, state = $4, tier = $5, attempts = $6, version = $7, next_escalation_at = $8, last_alert_at = $9,
	acknowledged_at = $10, acknowledged_by = $11, resolved_at = $12, resolved_by = $13,
	postmortem_review_due_at = $14, postmortem_actions_due_at = $15, title = $16, commander_user_id = $17
	WHERE tenant_id = $1 AND id = $2`

	FlowListIncidents = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents
	WHERE tenant_id = $1 AND id > $2
	ORDER BY id
	LIMIT $3`

	FlowListIncidentsByService = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents
	WHERE tenant_id = $1
	  AND (service = $2 OR ($3 <> '' AND service = $3))
	  AND (
		$4 = ''
		OR ($4 = 'OPEN' AND state IN ('declared', 'on_call_paged'))
		OR ($4 = 'ACKNOWLEDGED' AND state IN ('acknowledged', 'monitoring'))
		OR ($4 = 'RESOLVED' AND state = 'resolved')
	  )
	  AND id > $5
	ORDER BY id
	LIMIT $6`

	FlowCountOpen = `SELECT COUNT(*) FROM incident_management.incidents WHERE tenant_id = $1 AND state <> 'resolved'`

	FlowListOpen = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents
	WHERE tenant_id = $1 AND state <> 'resolved'
	ORDER BY severity, opened_at, id
	LIMIT $2`

	FlowListResolvedSince = `SELECT ` + incidentColumns + `
	FROM incident_management.incidents
	WHERE tenant_id = $1 AND state = 'resolved' AND resolved_at >= $2
	ORDER BY resolved_at DESC, id
	LIMIT $3`

	FlowAppendTimeline = `INSERT INTO incident_management.incident_timeline
	(tenant_id, id, incident_id, kind, alert_key, detail, occurred_at)
	VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
	ON CONFLICT (tenant_id, id) DO NOTHING`

	FlowAppendOutbox = `INSERT INTO incident_management.outbox
	(tenant_id, id, aggregate_type, aggregate_id, event_type, schema_version, payload_json, occurred_at)
	VALUES ($1, $2, $3, $4, $5, 'v1', $6::jsonb, $7)
	ON CONFLICT (tenant_id, id) DO NOTHING`

	FlowClaimDue = `UPDATE incident_management.incidents
	SET next_escalation_at = $2
	WHERE (tenant_id, id) IN (SELECT tenant_id, id FROM incident_management.incidents
		WHERE next_escalation_at <= $1
		ORDER BY next_escalation_at
		LIMIT $3
		FOR UPDATE SKIP LOCKED)
	RETURNING ` + incidentColumns

	FLOW_CHECK_INCIDENTS_STATE_DATA_DISAGREEMENT = `SELECT tenant_id, id, severity, state, next_escalation_at, acknowledged_at, acknowledged_by, resolved_at
	FROM incident_management.incidents
	WHERE (state IN ('acknowledged', 'monitoring') AND (acknowledged_at IS NULL OR acknowledged_by = '' OR next_escalation_at IS NOT NULL))
	   OR (state = 'resolved' AND (next_escalation_at IS NOT NULL OR resolved_at IS NULL))
	   OR (state IN ('declared', 'on_call_paged') AND (acknowledged_at IS NOT NULL OR resolved_at IS NOT NULL))`

	FLOW_CHECK_INCIDENTS_WITHOUT_TIMELINE = `SELECT i.tenant_id, i.id, i.state, i.version
	FROM incident_management.incidents i
	LEFT JOIN incident_management.incident_timeline t
	  ON t.tenant_id = i.tenant_id AND t.incident_id = i.id
	WHERE t.id IS NULL`

	FLOW_CHECK_INCIDENTS_OPEN_FINGERPRINT_DUPLICATES = `SELECT a.tenant_id, a.id, a.fingerprint, a.state, a.opened_at
	FROM incident_management.incidents a
	JOIN incident_management.incidents b
	  ON b.tenant_id = a.tenant_id AND b.fingerprint = a.fingerprint AND b.id <> a.id
	WHERE a.state <> 'resolved' AND b.state <> 'resolved'`

	FLOW_CHECK_WEBHOOK_INBOX_STATE_DATA_DISAGREEMENT = `SELECT tenant_id, id, received_at, processed_at, attempts
	FROM incident_management.webhook_inbox
	WHERE processed_at IS NOT NULL AND processed_at < received_at`
)

const (
	RelayReadScope  = `SET LOCAL ROLE svc_incident_management_worker`
	RelayResetScope = `RESET ROLE`
	RelaySelect     = `SELECT id::text, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload_json::text, occurred_at, headers::text
	FROM incident_management.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_incident_management_worker', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE incident_management.outbox SET published_at = now() WHERE tenant_id = $1 AND id::text = $2`

	RelayFail = `UPDATE incident_management.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id::text = $2 RETURNING attempts`
)
