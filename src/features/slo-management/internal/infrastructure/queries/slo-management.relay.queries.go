package queries

const (
	RelayReadScope  = `SET LOCAL ROLE cdc_slo_management`
	RelayResetScope = `RESET ROLE`
	RelaySelect     = `SELECT id::text, tenant_id, event_type, aggregate_type || '/' || aggregate_id, payload_json::text, occurred_at, headers::text
	FROM slo_management.slo_outbox_events
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayTenantScope = `SELECT set_config('role', 'svc_slo_management', true), set_config('app.current_tenant_id', $1, true)`
	RelayMark        = `UPDATE slo_management.slo_outbox_events SET published_at = now() WHERE tenant_id = $1 AND id::text = $2`

	RelayFail = `UPDATE slo_management.slo_outbox_events SET attempts = attempts + 1 WHERE tenant_id = $1 AND id::text = $2 RETURNING attempts`
)
