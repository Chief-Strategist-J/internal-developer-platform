package db

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/effect"
	"time"

	"internal-developer-platform/src/infra/db/queries"
	"internal-developer-platform/src/shared/snapshot"
)

type snapshotStore struct{ pool *sql.DB }

// NewSnapshotStore returns nil without a database, which makes every read live.
func NewSnapshotStore(pool *sql.DB) snapshot.Store {
	if pool == nil {
		return nil
	}
	return &snapshotStore{pool: pool}
}

func (s *snapshotStore) within(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	tx, err := BeginFeatureTx(ctx, s.pool, FeatureTxScope{Schema: PlatformFeature, Role: "svc_" + PlatformFeature, TenantID: tenantID})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

func (s *snapshotStore) Load(ctx context.Context, tenantID, key string) ([]byte, time.Time, error) {
	var payload []byte
	var at time.Time
	err := s.within(ctx, tenantID, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.LoadSnapshotSQL, tenantID, key).Scan(&payload, &at)
	})
	return payload, at, err
}

func (s *snapshotStore) Save(ctx context.Context, tenantID, key string, payload []byte) error {
	return s.within(ctx, tenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.SaveSnapshotSQL, tenantID, key, string(payload))
		return err
	})
}

func (s *snapshotStore) Expire(ctx context.Context, tenantID, key string) error {
	return s.within(ctx, tenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.ExpireSnapshotSQL, tenantID, key)
		return err
	})
}
