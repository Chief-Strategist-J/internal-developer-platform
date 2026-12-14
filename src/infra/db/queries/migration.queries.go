/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MIGRATION RUNNER QUERIES

1. Purpose:
  - Holds every SQL statement issued by the migration runner; values are bound parameters only (DC-173).

2. Invariants:
  - Zero inline comments inside function bodies (C-01).
*/
package queries

const (
	MigrationLockName      = "idp:schema-migrations"
	CurrentRoleSuperSQL    = `SELECT rolsuper FROM pg_roles WHERE rolname = current_user`
	SetConfigSessionSQL    = `SELECT set_config($1, $2, false)`
	TrackingHasChecksumSQL = `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'platform' AND table_name = 'schema_migrations' AND column_name = 'checksum')`
	SelectAppliedSQL       = `SELECT filename, checksum FROM platform.schema_migrations`
	RenameAppliedSQL       = `UPDATE platform.schema_migrations SET filename = $1 WHERE filename = $2
		AND NOT EXISTS (SELECT 1 FROM platform.schema_migrations WHERE filename = $1)`
	AdoptChecksumSQL = `UPDATE platform.schema_migrations SET checksum = $1, version = $2 WHERE filename = $3 AND checksum IS NULL`
	ResetRoleSQL     = `RESET ROLE`
	ResetSessionSQL  = `RESET lock_timeout; RESET statement_timeout; RESET ROLE`
	RowsTouchedSQL   = `SELECT coalesce(sum(n_tup_ins + n_tup_upd + n_tup_del), 0)::bigint FROM pg_stat_xact_all_tables`
	IndexValiditySQL = `SELECT i.indisvalid FROM pg_index i WHERE i.indexrelid = to_regclass($1)`
	InsertAppliedSQL = `INSERT INTO platform.schema_migrations (filename, version, checksum, duration_ms, lock_retries, rows_touched, operator) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	FinishAppliedSQL = `UPDATE platform.schema_migrations SET duration_ms = $1, lock_retries = $2 WHERE filename = $3`
)

var EnsureTrackingTableSQL = []string{
	`CREATE SCHEMA IF NOT EXISTS platform`,
	`CREATE TABLE IF NOT EXISTS platform.schema_migrations (filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`,
}

const UpgradeTrackingTableSQL = `ALTER TABLE platform.schema_migrations
	ADD COLUMN IF NOT EXISTS version TEXT,
	ADD COLUMN IF NOT EXISTS checksum TEXT,
	ADD COLUMN IF NOT EXISTS duration_ms BIGINT,
	ADD COLUMN IF NOT EXISTS lock_retries INTEGER,
	ADD COLUMN IF NOT EXISTS rows_touched BIGINT,
	ADD COLUMN IF NOT EXISTS operator TEXT`
