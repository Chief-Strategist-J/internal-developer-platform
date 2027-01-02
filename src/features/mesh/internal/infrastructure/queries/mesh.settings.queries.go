/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SETTINGS QUERIES

  - The update applies only to the version the caller read.
*/
package queries

const (
	SelectSettings = "SELECT request_timeout_seconds, max_items, default_window_seconds, max_window_seconds, window_choices_minutes, version FROM mesh.platform_settings"
	UpsertSettings = "INSERT INTO mesh.platform_settings (request_timeout_seconds, max_items, default_window_seconds, max_window_seconds, window_choices_minutes, updated_by, version) VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (singleton) DO UPDATE SET request_timeout_seconds = $1, max_items = $2, default_window_seconds = $3, max_window_seconds = $4, window_choices_minutes = $5, updated_by = $6, version = $7 WHERE platform_settings.version = $7 - 1"
	InsertOutbox   = "INSERT INTO mesh.outbox (tenant_id, id, aggregate_id, event_type, payload) VALUES ($1,$2,$3,$4,$5)"
)

const (
	RelayReadScope   = `SET LOCAL ROLE cdc_mesh`
	RelayResetScope  = `RESET ROLE`
	RelayTenantScope = `SELECT set_config('role', 'svc_mesh', true), set_config('app.tenant_id', $1, true)`
	RelaySelect      = `SELECT id::text, tenant_id::text, event_type, aggregate_id, payload, occurred_at FROM mesh.outbox
	WHERE published_at IS NULL AND attempts < COALESCE(NULLIF(current_setting('app.outbox_max_attempts', true), '')::int, attempts + 1) ORDER BY attempts, occurred_at, id LIMIT $1`
	RelayMark = `UPDATE mesh.outbox SET published_at = now() WHERE tenant_id = $1 AND id = $2::uuid`
	RelayFail = `UPDATE mesh.outbox SET attempts = attempts + 1 WHERE tenant_id = $1 AND id = $2::uuid RETURNING attempts`
)
