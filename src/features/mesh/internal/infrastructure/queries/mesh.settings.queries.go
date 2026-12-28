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
