/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED POSTGRES SESSION PRELUDE QUERIES

1. Purpose:
  - Holds parameterized PostgreSQL session setting SQL used by db.pool.go.

2. Invariants:
  - Zero inline comments inside function bodies (C-01).
*/
package queries

const (
	SetCurrentTenantSessionSQL = `SELECT set_config('app.current_tenant_id', $1, true)`
	SetTenantIDSessionSQL      = `SELECT set_config('app.tenant_id', $1, true)`
	SetTraceparentSessionSQL   = `SELECT set_config('app.traceparent', $1, true)`

	SetPlatformScopeSessionSQL = `SELECT set_config('app.statement_scope', 'platform', true)`
	TryAdvisoryLockSQL         = `SELECT pg_try_advisory_lock(hashtext($1))`
	AdvisoryUnlockSQL          = `SELECT pg_advisory_unlock(hashtext($1))`
	TryAdvisoryXactLockSQL     = `SELECT pg_try_advisory_xact_lock(hashtext($1))`
	PruneExpiredRecordsSQL     = `SELECT table_name, deleted_count FROM platform.prune_expired_records($1)`
	OffboardTenantSQL          = `SELECT platform.offboard_tenant($1, $2)`
)
