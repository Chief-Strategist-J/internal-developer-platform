/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES IDEMPOTENCY STORE ADAPTER (v3.0 Infrastructure)

1. Purpose:
  - Implements fenced acquire, lease expiry takeover, replay lookup, completion persistence,
    pending_confirmation escalation, and pre-effect release against platform.idempotency_record (AP-41).
  - Uses centralized SQL from src/infra/db/queries and OB v4.0 instrument spans with code location and error origin.

2. Invariants:
  - Zero inline SQL strings; zero inline comments inside function bodies (C-01).
  - Every function <= 30 lines and <= 5 parameters.
*/
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/types"
)

type PostgresIdempotencyStore struct {
	db *sql.DB
}

type pgIdempotencyRow struct {
	fingerprint string
	state       string
	fence       int64
	respStatus  sql.NullInt64
	headersRaw  string
	body        []byte
	operationID string
	leaseUntil  time.Time
	expiresAt   time.Time
}

func NewPostgresIdempotencyStore(db *sql.DB) *PostgresIdempotencyStore {
	if db == nil {
		return nil
	}
	return &PostgresIdempotencyStore{db: db}
}

func (s *PostgresIdempotencyStore) inPlatformRole(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := BeginFeatureTx(ctx, s.db, FeatureTxScope{Schema: PlatformFeature, Role: "svc_" + PlatformFeature, Platform: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresIdempotencyStore) exec(ctx context.Context, query string, args ...any) (int64, error) {
	var affected int64
	err := s.inPlatformRole(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		affected, err = res.RowsAffected()
		return err
	})
	return affected, err
}

func (s *PostgresIdempotencyStore) queryRow(ctx context.Context, dest []any, query string, args ...any) error {
	return s.inPlatformRole(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, query, args...).Scan(dest...)
	})
}

func (s *PostgresIdempotencyStore) tryInsertFresh(ctx context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (bool, error) {
	n, err := s.exec(
		ctx,
		queries.InsertFreshIdempotencyRecordSQL,
		scope.PrincipalID, scope.RouteTpl, scope.Key, scope.Fingerprint,
		float64(cfg.LeaseSeconds), float64(cfg.RetentionSeconds),
	)
	if err != nil {
		return false, instrument.FromExternal(err)
	}
	return n == 1, nil
}

func (s *PostgresIdempotencyStore) fetchRecord(ctx context.Context, scope types.IdempotencyScope) (pgIdempotencyRow, error) {
	var row pgIdempotencyRow
	err := s.queryRow(
		ctx,
		[]any{
			&row.fingerprint, &row.state, &row.fence, &row.respStatus,
			&row.headersRaw, &row.body, &row.operationID, &row.leaseUntil, &row.expiresAt,
		},
		queries.SelectIdempotencyRecordSQL,
		scope.PrincipalID, scope.RouteTpl, scope.Key,
	)
	if err != nil {
		return row, instrument.FromExternal(err)
	}
	return row, nil
}

func (s *PostgresIdempotencyStore) reclaimExpired(ctx context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error) {
	var newFence int64
	err := s.queryRow(
		ctx,
		[]any{&newFence},
		queries.ReclaimExpiredIdempotencyRecordSQL,
		scope.PrincipalID, scope.RouteTpl, scope.Key, scope.Fingerprint,
		float64(cfg.LeaseSeconds), float64(cfg.RetentionSeconds),
	)
	if err == nil {
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeAcquired, Fence: newFence}, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeInProgress}, nil
	}
	return nil, instrument.FromExternal(err)
}

func (s *PostgresIdempotencyStore) takeoverLease(ctx context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) *types.IdempotencyAcquireResult {
	var newFence int64
	err := s.queryRow(
		ctx,
		[]any{&newFence},
		queries.TakeoverExpiredLeaseIdempotencySQL,
		scope.PrincipalID, scope.RouteTpl, scope.Key, float64(cfg.LeaseSeconds),
	)
	if err == nil {
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeAcquired, Fence: newFence}
	}
	return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeInProgress}
}

func decodeIdempotencyReplayRow(row pgIdempotencyRow) *types.IdempotencyAcquireResult {
	hdrs := make(map[string]string)
	if row.headersRaw != "" {
		_ = json.Unmarshal([]byte(row.headersRaw), &hdrs)
	}
	status := 200
	if row.respStatus.Valid {
		status = int(row.respStatus.Int64)
	}
	return &types.IdempotencyAcquireResult{
		Outcome:    types.IdempotencyOutcomeReplay,
		StatusCode: status,
		Headers:    hdrs,
		Body:       row.body,
	}
}

func (s *PostgresIdempotencyStore) Acquire(ctx context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error) {
	var out *types.IdempotencyAcquireResult
	err := instrument.Span(ctx, "db.idempotency.acquire", func(sCtx context.Context) error {
		inserted, insErr := s.tryInsertFresh(sCtx, scope, cfg)
		if insErr != nil {
			return insErr
		}
		if inserted {
			out = &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeAcquired, Fence: 1}
			return nil
		}
		row, selErr := s.fetchRecord(sCtx, scope)
		if selErr != nil {
			return selErr
		}
		now := time.Now().UTC()
		if !row.expiresAt.After(now) {
			var recErr error
			out, recErr = s.reclaimExpired(sCtx, scope, cfg)
			return recErr
		}
		if row.fingerprint != scope.Fingerprint {
			out = &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeReused}
			return nil
		}
		out = s.evaluateActiveRow(sCtx, scope, row, now, cfg)
		return nil
	}, attribute.String("idempotency.route", scope.RouteTpl))
	return out, err
}

func (s *PostgresIdempotencyStore) evaluateActiveRow(
	ctx context.Context,
	scope types.IdempotencyScope,
	row pgIdempotencyRow,
	now time.Time,
	cfg config.APIIdempotencyConfig,
) *types.IdempotencyAcquireResult {
	if row.state == constants.IdempotencyStateCompleted {
		return decodeIdempotencyReplayRow(row)
	}
	if row.state == constants.IdempotencyStatePendingConfirmation {
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomePendingConfirmation, OperationID: row.operationID}
	}
	if row.leaseUntil.After(now) {
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeInProgress}
	}
	return s.takeoverLease(ctx, scope, cfg)
}

func (s *PostgresIdempotencyStore) Complete(ctx context.Context, in types.IdempotencyCompleteInput) {
	_ = instrument.Span(ctx, "db.idempotency.complete", func(sCtx context.Context) error {
		hdrJSON, _ := json.Marshal(in.Headers)
		if len(hdrJSON) == 0 {
			hdrJSON = []byte("{}")
		}
		_, err := s.exec(
			sCtx,
			queries.CompleteIdempotencyRecordSQL,
			in.Scope.PrincipalID, in.Scope.RouteTpl, in.Scope.Key, in.Fence,
			in.StatusCode, string(hdrJSON), in.Body, in.OperationID,
		)
		return instrument.FromExternal(err)
	}, attribute.Int("http.status_code", in.StatusCode))
}

func (s *PostgresIdempotencyStore) MarkPending(ctx context.Context, scope types.IdempotencyScope, fence int64, opID string) {
	_ = instrument.Span(ctx, "db.idempotency.mark_pending", func(sCtx context.Context) error {
		_, err := s.exec(
			sCtx,
			queries.MarkPendingIdempotencyRecordSQL,
			scope.PrincipalID, scope.RouteTpl, scope.Key, fence, opID,
		)
		return instrument.FromExternal(err)
	}, attribute.String("idempotency.operation_id", opID))
}

func (s *PostgresIdempotencyStore) Release(ctx context.Context, scope types.IdempotencyScope, fence int64) {
	_ = instrument.Span(ctx, "db.idempotency.release", func(sCtx context.Context) error {
		_, err := s.exec(
			sCtx,
			queries.ReleaseIdempotencyRecordSQL,
			scope.PrincipalID, scope.RouteTpl, scope.Key, fence,
		)
		return instrument.FromExternal(err)
	})
}

func (s *PostgresIdempotencyStore) FindOperation(ctx context.Context, principalID, opID string) (string, int, error) {
	var state string
	var status int
	err := instrument.Span(ctx, "db.idempotency.find_operation", func(sCtx context.Context) error {
		return s.queryRow(sCtx, []any{&state, &status}, queries.SelectOperationSQL, principalID, opID)
	}, attribute.String("idempotency.operation_id", opID))
	return state, status, err
}
