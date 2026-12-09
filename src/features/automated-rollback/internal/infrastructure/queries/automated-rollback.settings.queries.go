/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK SETTINGS & OUTBOX RELAY SQL (V.3 role 12, D-01, G-09)

1. Purpose:
   - Centralizes SQL for the per-tenant settings override layer, its immutable history, and the outbox relay.
2. Invariants:
   - Settings statements are tenant-scoped under FORCE RLS; relay statements run in explicit platform scope.
   - Zero inline comments below this header.
*/

package queries

const (
	QueryGetTenantSettings = `
SELECT tenant_id, settings, version, updated_by, updated_at
FROM automated_rollback.rollback_settings
WHERE tenant_id = $1;`

	QueryInsertTenantSettings = `
INSERT INTO automated_rollback.rollback_settings (tenant_id, settings, version, updated_by, created_at, updated_at)
VALUES ($1, $2, 1, $3, $4, $4)
ON CONFLICT (tenant_id) DO NOTHING;`

	QueryUpdateTenantSettingsCAS = `
UPDATE automated_rollback.rollback_settings
SET settings = $1, version = version + 1, updated_by = $2, updated_at = $3
WHERE tenant_id = $4 AND version = $5;`

	QueryInsertSettingsHistory = `
INSERT INTO automated_rollback.rollback_settings_history (tenant_id, id, version, settings, updated_by, changed_at)
VALUES ($1, $2, $3, $4, $5, $6);`

	QueryFetchUnpublishedOutbox = `
SELECT id, tenant_id, aggregate_id, event_type, payload, occurred_at, attempts
FROM automated_rollback.outbox
WHERE published_at IS NULL AND parked_at IS NULL
ORDER BY occurred_at ASC, id ASC
LIMIT $1;`

	QueryMarkOutboxPublished = `
UPDATE automated_rollback.outbox
SET published_at = NOW()
WHERE tenant_id = $1 AND id = $2 AND published_at IS NULL;`

	QueryRecordOutboxFailure = `
UPDATE automated_rollback.outbox
SET attempts = attempts + 1,
    last_error = $3,
    parked_at = CASE WHEN attempts + 1 >= $4 THEN NOW() ELSE NULL END
WHERE tenant_id = $1 AND id = $2 AND published_at IS NULL
RETURNING parked_at IS NOT NULL;`
)
