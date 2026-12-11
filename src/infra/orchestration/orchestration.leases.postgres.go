/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES FENCING LEASE STORE (H-63)

 1. Role:
    - Postgres-authoritative lease store: one row per lease key; the token column is the
    monotonically increasing fencing token, bumped only on a successful acquisition.
 2. Invariants:
    - Acquisition is a single atomic upsert; a held, unexpired lease of another owner is never taken.
    - A token validates only when it equals the stored token; unissued and stale tokens are rejected.
    - Database errors fail closed. Zero feature imports; every function <= 30 non-blank lines.
*/
package orchestration

import (
	"context"
	"database/sql"
	"time"
)

const (
	acquireLeaseSQL = `
		INSERT INTO deployment_orchestrator.step_leases AS l (lease_key, owner, token, expires_at)
		VALUES ($1, $2, 1, NOW() + make_interval(secs => $3::double precision))
		ON CONFLICT (lease_key) DO UPDATE
		SET owner = EXCLUDED.owner, token = l.token + 1, expires_at = EXCLUDED.expires_at, updated_at = NOW()
		WHERE l.owner = EXCLUDED.owner OR l.expires_at <= NOW()
		RETURNING token`
	validateLeaseSQL = `SELECT token FROM deployment_orchestrator.step_leases WHERE lease_key = $1`
	releaseLeaseSQL  = `UPDATE deployment_orchestrator.step_leases SET expires_at = NOW(), updated_at = NOW() WHERE lease_key = $1 AND owner = $2`
)

type PostgresLeaseStore struct {
	db        *sql.DB
	opTimeout time.Duration
}

func NewPostgresLeaseStore(db *sql.DB, opTimeout time.Duration) *PostgresLeaseStore {
	return &PostgresLeaseStore{db: db, opTimeout: opTimeout}
}

func (s *PostgresLeaseStore) opContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), s.opTimeout)
}

func (s *PostgresLeaseStore) AcquireLease(key, owner string, ttl time.Duration) (int64, bool) {
	if s.db == nil || key == "" || owner == "" || ttl <= 0 {
		return 0, false
	}
	ctx, cancel := s.opContext()
	defer cancel()
	var token int64
	err := s.db.QueryRowContext(ctx, acquireLeaseSQL, key, owner, ttl.Seconds()).Scan(&token)
	if err != nil {
		return 0, false
	}
	return token, true
}

func (s *PostgresLeaseStore) ReleaseLease(key, owner string) {
	if s.db == nil {
		return
	}
	ctx, cancel := s.opContext()
	defer cancel()
	_, _ = s.db.ExecContext(ctx, releaseLeaseSQL, key, owner)
}

func (s *PostgresLeaseStore) ValidateToken(key string, token int64) bool {
	if s.db == nil || token <= 0 {
		return false
	}
	ctx, cancel := s.opContext()
	defer cancel()
	var current int64
	if err := s.db.QueryRowContext(ctx, validateLeaseSQL, key).Scan(&current); err != nil {
		return false
	}
	return token == current
}
