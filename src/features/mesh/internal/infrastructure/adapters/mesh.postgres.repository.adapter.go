/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh POSTGRES REPOSITORY

  - One platform settings row; every change and every enrollment writes an audit event to the outbox.
  - Unsaved settings fail closed for callers that need a limit.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

const (
	dbSchema = "mesh"
	dbRole   = "svc_mesh"
)

var _ ports.MeshStorePort = (*PostgresRepositoryAdapter)(nil)

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(pool *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: pool}
}

func (a *PostgresRepositoryAdapter) within(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	return a.withinScope(ctx, db.FeatureTxScope{Schema: dbSchema, Role: dbRole, TenantID: tenantID}, fn)
}

func (a *PostgresRepositoryAdapter) withinPlatform(ctx context.Context, fn func(*sql.Tx) error) error {
	return a.withinScope(ctx, db.FeatureTxScope{Schema: dbSchema, Role: dbRole, Platform: true}, fn)
}

func (a *PostgresRepositoryAdapter) withinScope(ctx context.Context, scope db.FeatureTxScope, fn func(*sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, scope)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return db.MapPostgresError(err, nil, nil)
	}
	return db.MapPostgresError(tx.Commit(), nil, nil)
}

func (a *PostgresRepositoryAdapter) Settings(ctx context.Context) (contracts.PlatformSettings, error) {
	out := contracts.PlatformSettings{WindowChoicesMinutes: []int{}}
	err := a.withinPlatform(ctx, func(tx *sql.Tx) error {
		var choices pq.Int64Array
		err := tx.QueryRowContext(ctx, queries.SelectSettings).Scan(&out.RequestTimeoutSeconds, &out.MaxItems,
			&out.DefaultWindowSeconds, &out.MaxWindowSeconds, &choices, &out.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		for _, choice := range choices {
			out.WindowChoicesMinutes = append(out.WindowChoicesMinutes, int(choice))
		}
		out.Configured = err == nil
		return err
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) Limits(ctx context.Context) (contracts.PlatformSettings, error) {
	out, err := a.Settings(ctx)
	if err == nil && !out.Configured {
		err = sharedErrors.NewConflictError("mesh settings are not saved yet; a PlatformAdmin sets them on the Mesh Settings tab")
	}
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveSettings(ctx context.Context, scope contracts.Scope, s contracts.PlatformSettings) error {
	event := auditEvent{aggregate: contracts.AggregateSettings, kind: contracts.EventSettingsSet, actor: scope.ActorID, data: s}
	return a.audited(ctx, scope.TenantID, event, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, queries.UpsertSettings, s.RequestTimeoutSeconds, s.MaxItems,
			s.DefaultWindowSeconds, s.MaxWindowSeconds, pq.Array(s.WindowChoicesMinutes), scope.ActorID, s.Version)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, sharedErrors.NewPreconditionFailedError("the settings changed since they were read"))
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) Record(ctx context.Context, e contracts.AuditEntry) error {
	event := auditEvent{aggregate: e.Namespace, kind: e.Action, actor: e.ActorID, data: map[string]string{"clusterId": e.ClusterID, "namespace": e.Namespace}}
	return a.audited(ctx, e.TenantID, event, func(*sql.Tx) error { return nil })
}

type auditEvent struct {
	aggregate string
	kind      string
	actor     string
	data      any
}

func (a *PostgresRepositoryAdapter) audited(ctx context.Context, tenantID string, e auditEvent, write func(*sql.Tx) error) error {
	tenant := utils.TenantUUID(tenantID)
	return a.within(ctx, tenant, func(tx *sql.Tx) error {
		if err := write(tx); err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]any{"actor": e.actor, "change": e.data})
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, queries.InsertOutbox, tenant, id, e.aggregate, e.kind+contracts.EventVersion, payload)
		return err
	})
}
