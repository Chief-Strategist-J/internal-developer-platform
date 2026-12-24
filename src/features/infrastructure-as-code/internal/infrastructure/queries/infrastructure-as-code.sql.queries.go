/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE SQL QUERIES (V.3 role 12, Invariant D)

1. Purpose:
   - Every named, parameterized statement of the PostgreSQL repository adapter, so adapters hold zero inline SQL.
2. Invariants:
   - Tenant-scoped statements filter on tenant_id in addition to FORCE ROW LEVEL SECURITY (defence in depth).
   - Platform statements run only under the explicit platform statement scope and never write tenant ledgers.
   - Optimistic writes fence on the stored version.
   - Zero inline comments below this header.
*/

package queries

const SetPlatformScopeSQL = `SET LOCAL app.statement_scope = 'platform'`

const (
	InsertRunSQL = `INSERT INTO runs (tenant_id, id, public_id, requester_id, cloud, stack_key, status, idempotency_key, request_hash, doc, version, created_at, updated_at)
		VALUES ($1, $2, $2, $3, $4, $5, $6, $7, $8, $9, 1, $10, $10) ON CONFLICT DO NOTHING`
	SelectRunByIdemSQL = `SELECT id, requester_id, idempotency_key, request_hash, doc, version FROM runs WHERE tenant_id = $1 AND idempotency_key = $2`
	SelectRunSQL       = `SELECT id, requester_id, idempotency_key, request_hash, doc, version FROM runs WHERE tenant_id = $1 AND id = $2`
	ListRunsSQL        = `SELECT id, requester_id, idempotency_key, request_hash, doc, version FROM runs
		WHERE tenant_id = $1 AND ($2 = '' OR status = $2) ORDER BY id LIMIT $3`
	UpdateRunSQL = `UPDATE runs SET status = $3, doc = $4, version = version + 1, updated_at = $5 WHERE tenant_id = $1 AND id = $2 AND version = $6`

	TenantSpendSQL    = `SELECT COALESCE(SUM(monthly), 0) FROM resources WHERE tenant_id = $1 AND status = $2`
	SelectResourceSQL = `SELECT doc, version FROM resources WHERE tenant_id = $1 AND id = $2`
	ListResourcesSQL  = `SELECT doc, version FROM resources WHERE tenant_id = $1 AND ($2 = '' OR env = $2) AND ($3 = '' OR cloud = $3) AND id > $4 ORDER BY id LIMIT NULLIF($5, 0)`
	UpsertResourceSQL = `INSERT INTO resources (tenant_id, id, public_id, stack_key, cloud, env, module, data_bearing, monthly, status, expires_at, doc, version)
		VALUES ($1, $2, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 1)
		ON CONFLICT (tenant_id, id) DO UPDATE SET status = EXCLUDED.status, monthly = EXCLUDED.monthly, expires_at = EXCLUDED.expires_at,
		doc = EXCLUDED.doc, version = resources.version + 1`

	SelectSettingsSQL = `SELECT budget_usd, change_threshold_usd, updated_by, updated_at, version FROM tenant_settings WHERE tenant_id = $1 AND id = $2`
	UpsertSettingsSQL = `INSERT INTO tenant_settings (tenant_id, id, budget_usd, change_threshold_usd, updated_by, updated_at, version)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant_id, id) DO UPDATE SET budget_usd = EXCLUDED.budget_usd, change_threshold_usd = EXCLUDED.change_threshold_usd,
		updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at, version = EXCLUDED.version
		WHERE tenant_settings.version = EXCLUDED.version - 1`

	SelectSavingsSQL = `SELECT doc, version FROM savings WHERE tenant_id = $1 AND id = $2`
	ListSavingsSQL   = `SELECT doc, version FROM savings WHERE tenant_id = $1 AND id > $2 ORDER BY id LIMIT NULLIF($3, 0)`
	UpsertSavingsSQL = `INSERT INTO savings (tenant_id, id, public_id, resource_id, status, doc, version, created_at)
		VALUES ($1, $2, $2, $3, $4, $5, $6::bigint + 1, $7)
		ON CONFLICT (tenant_id, id) DO UPDATE SET status = EXCLUDED.status, doc = EXCLUDED.doc, version = savings.version + 1
		WHERE savings.version = $6::bigint`

	SelectDriftSQL = `SELECT doc, version FROM drift_findings WHERE tenant_id = $1 AND id = $2`
	ListDriftSQL   = `SELECT doc, version FROM drift_findings WHERE tenant_id = $1 AND ($2 = '' OR stack_key = $2) AND id > $3 ORDER BY id LIMIT NULLIF($4, 0)`
	UpsertDriftSQL = `INSERT INTO drift_findings (tenant_id, id, public_id, stack_key, status, doc, version, created_at)
		VALUES ($1, $2, $2, $3, $4, $5, $6::bigint + 1, $7)
		ON CONFLICT (tenant_id, id) DO UPDATE SET status = EXCLUDED.status, doc = EXCLUDED.doc, version = drift_findings.version + 1
		WHERE drift_findings.version = $6::bigint`

	SelectStackSQL = `SELECT cloud, status, lock_run_id, locked_at, state_hash, lineage, resource_count, serial, last_drift_at, version FROM stacks WHERE tenant_id = $1 AND id = $2`
	UpsertStackSQL = `INSERT INTO stacks (tenant_id, id, cloud, status, lock_run_id, locked_at, state_hash, lineage, resource_count, serial, last_drift_at, version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 1)
		ON CONFLICT (tenant_id, id) DO UPDATE SET status = EXCLUDED.status, state_hash = EXCLUDED.state_hash, lineage = EXCLUDED.lineage,
		resource_count = EXCLUDED.resource_count, serial = EXCLUDED.serial, last_drift_at = EXCLUDED.last_drift_at, version = stacks.version + 1`
	TryLockSQL = `INSERT INTO stacks (tenant_id, id, cloud, lock_run_id, locked_at) VALUES ($1, $2::text, split_part($2::text, '/', 1), $3, $4)
		ON CONFLICT (tenant_id, id) DO UPDATE SET lock_run_id = EXCLUDED.lock_run_id, locked_at = EXCLUDED.locked_at
		WHERE stacks.lock_run_id = '' OR stacks.lock_run_id = EXCLUDED.lock_run_id`
	UnlockSQL = `UPDATE stacks SET lock_run_id = '' WHERE tenant_id = $1 AND id = $2 AND lock_run_id = $3`

	InsertStateVersionSQL = `INSERT INTO state_versions (tenant_id, id, run_id, stack_key, state_hash, lineage, serial, resource_count)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	InsertOutboxSQL = `INSERT INTO outbox (tenant_id, id, aggregate_id, event_type, payload, occurred_at, trace_context) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`

	PlatformActiveRunsSQL = `SELECT id, requester_id, idempotency_key, request_hash, doc, version FROM runs r
		WHERE (r.status = ANY($1) AND (r.status <> $2 OR NOT EXISTS (SELECT 1 FROM stacks s WHERE s.tenant_id = r.tenant_id AND s.id = r.stack_key
			AND (s.status = $3 OR s.lock_run_id NOT IN ('', r.id)))))
		OR (r.status = $4 AND (r.created_at < $5 OR (r.doc->>'plannedAt')::timestamptz < $6))
		ORDER BY r.status = $2, r.created_at, r.id LIMIT $7`
	PlatformCountActiveSQL = `SELECT COUNT(*) FROM runs WHERE cloud = $1 AND status = ANY($2)`
	PlatformStuckLocksSQL  = `SELECT tenant_id, id, cloud, status, lock_run_id, locked_at, state_hash, lineage, resource_count, serial, last_drift_at, version
		FROM stacks WHERE lock_run_id <> '' AND locked_at < $1`
	PlatformDriftStacksSQL = `SELECT tenant_id, id, cloud, status, lock_run_id, locked_at, state_hash, lineage, resource_count, serial, last_drift_at, version
		FROM stacks WHERE status = $1 AND lock_run_id = '' AND last_drift_at < $2 ORDER BY last_drift_at LIMIT $3`
	PlatformExpiredResourcesSQL = `SELECT doc, version FROM resources WHERE status = $1 AND expires_at IS NOT NULL AND expires_at < $2 ORDER BY expires_at LIMIT $3`
	PlatformFetchOutboxSQL      = `SELECT tenant_id, id, aggregate_id, event_type, payload::text, occurred_at, trace_context::text FROM outbox
		WHERE published_at IS NULL ORDER BY occurred_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`
	PlatformMarkPublishedSQL = `UPDATE outbox SET published_at = $2 WHERE id = $1 AND published_at IS NULL`
)
