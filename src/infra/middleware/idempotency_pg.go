/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES STORAGE BACKEND FOR IDEMPOTENCY LEDGER

1. Purpose:
   - Implements fenced acquire, lease expiry takeover, replay lookup, completion persistence,
     pending_confirmation escalation, and pre-effect release against platform.idempotency_record (AP-41).
2. Invariants:
   - Every function <= 30 lines and <= 5 parameters (structured DTOs used across storage calls).
   - Uses conditional fence checks (WHERE fence = $N) so stale fenced holders cannot overwrite outcomes.
   - Zero inline comments inside function bodies (C-01).
*/
package middleware

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/infra/config"
)

type pgAcquireOutcome int

const (
	pgOutcomeAcquired pgAcquireOutcome = iota
	pgOutcomeReplay
	pgOutcomeInProgress
	pgOutcomeReused
	pgOutcomePendingConfirmation
)

type idempScope struct {
	principalID string
	routeTpl    string
	key         string
	fingerprint string
}

type pgCompleteInput struct {
	scope       idempScope
	fence       int64
	statusCode  int
	headers     map[string]string
	body        []byte
	operationID string
}

type pgRecordRow struct {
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

type pgAcquireResult struct {
	outcome     pgAcquireOutcome
	fence       int64
	statusCode  int
	headers     map[string]string
	body        []byte
	operationID string
}

func (m *IdempotencyMiddleware) tryInsertFreshPG(ctx context.Context, scope idempScope, cfg config.APIIdempotencyConfig) (bool, error) {
	res, err := m.db.ExecContext(
		ctx,
		`INSERT INTO platform.idempotency_record
		 (principal_id, route_template, idempotency_key, fingerprint, state, fence, lease_until, expires_at)
		 VALUES ($1, $2, $3, $4, 'in_progress', 1, NOW() + make_interval(secs => $5), NOW() + make_interval(secs => $6))
		 ON CONFLICT (principal_id, route_template, idempotency_key) DO NOTHING`,
		scope.principalID, scope.routeTpl, scope.key, scope.fingerprint,
		float64(cfg.LeaseSeconds), float64(cfg.RetentionSeconds),
	)
	if err != nil {
		return false, err
	}
	n, rErr := res.RowsAffected()
	return rErr == nil && n == 1, nil
}

func (m *IdempotencyMiddleware) fetchRecordPG(ctx context.Context, scope idempScope) (pgRecordRow, error) {
	var row pgRecordRow
	err := m.db.QueryRowContext(
		ctx,
		`SELECT fingerprint, state, fence, response_status, response_headers::text,
		        response_body, operation_public_id, lease_until, expires_at
		 FROM platform.idempotency_record
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3`,
		scope.principalID, scope.routeTpl, scope.key,
	).Scan(
		&row.fingerprint, &row.state, &row.fence, &row.respStatus,
		&row.headersRaw, &row.body, &row.operationID, &row.leaseUntil, &row.expiresAt,
	)
	return row, err
}

func (m *IdempotencyMiddleware) reclaimExpiredPG(ctx context.Context, scope idempScope, cfg config.APIIdempotencyConfig) (*pgAcquireResult, error) {
	var newFence int64
	err := m.db.QueryRowContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET fingerprint = $4, state = 'in_progress', fence = fence + 1,
		     response_status = NULL, response_headers = '{}'::jsonb, response_body = NULL,
		     operation_public_id = '', lease_until = NOW() + make_interval(secs => $5),
		     expires_at = NOW() + make_interval(secs => $6)
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND expires_at <= NOW()
		 RETURNING fence`,
		scope.principalID, scope.routeTpl, scope.key, scope.fingerprint,
		float64(cfg.LeaseSeconds), float64(cfg.RetentionSeconds),
	).Scan(&newFence)
	if err == nil {
		return &pgAcquireResult{outcome: pgOutcomeAcquired, fence: newFence}, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return &pgAcquireResult{outcome: pgOutcomeInProgress}, nil
	}
	return nil, err
}

func (m *IdempotencyMiddleware) takeoverLeasePG(ctx context.Context, scope idempScope, cfg config.APIIdempotencyConfig) *pgAcquireResult {
	var newFence int64
	err := m.db.QueryRowContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET fence = fence + 1, lease_until = NOW() + make_interval(secs => $4)
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3
		   AND state = 'in_progress' AND lease_until <= NOW()
		 RETURNING fence`,
		scope.principalID, scope.routeTpl, scope.key, float64(cfg.LeaseSeconds),
	).Scan(&newFence)
	if err == nil {
		return &pgAcquireResult{outcome: pgOutcomeAcquired, fence: newFence}
	}
	return &pgAcquireResult{outcome: pgOutcomeInProgress}
}

func decodeReplayRow(row pgRecordRow) *pgAcquireResult {
	hdrs := make(map[string]string)
	if row.headersRaw != "" {
		_ = json.Unmarshal([]byte(row.headersRaw), &hdrs)
	}
	status := 200
	if row.respStatus.Valid {
		status = int(row.respStatus.Int64)
	}
	return &pgAcquireResult{
		outcome:    pgOutcomeReplay,
		statusCode: status,
		headers:    hdrs,
		body:       row.body,
	}
}

func (m *IdempotencyMiddleware) acquirePG(ctx context.Context, scope idempScope, cfg config.APIIdempotencyConfig) (*pgAcquireResult, error) {
	inserted, err := m.tryInsertFreshPG(ctx, scope, cfg)
	if err != nil {
		return nil, err
	}
	if inserted {
		return &pgAcquireResult{outcome: pgOutcomeAcquired, fence: 1}, nil
	}
	row, err := m.fetchRecordPG(ctx, scope)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if !row.expiresAt.After(now) {
		return m.reclaimExpiredPG(ctx, scope, cfg)
	}
	if row.fingerprint != scope.fingerprint {
		return &pgAcquireResult{outcome: pgOutcomeReused}, nil
	}
	return m.evaluateActiveRowPG(ctx, scope, row, now, cfg), nil
}

func (m *IdempotencyMiddleware) evaluateActiveRowPG(
	ctx context.Context,
	scope idempScope,
	row pgRecordRow,
	now time.Time,
	cfg config.APIIdempotencyConfig,
) *pgAcquireResult {
	if row.state == "completed" {
		return decodeReplayRow(row)
	}
	if row.state == "pending_confirmation" {
		return &pgAcquireResult{outcome: pgOutcomePendingConfirmation, operationID: row.operationID}
	}
	if row.leaseUntil.After(now) {
		return &pgAcquireResult{outcome: pgOutcomeInProgress}
	}
	return m.takeoverLeasePG(ctx, scope, cfg)
}

func (m *IdempotencyMiddleware) completePG(ctx context.Context, in pgCompleteInput) {
	hdrJSON, _ := json.Marshal(in.headers)
	if len(hdrJSON) == 0 {
		hdrJSON = []byte("{}")
	}
	_, _ = m.db.ExecContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET state = 'completed', response_status = $5, response_headers = $6::jsonb,
		     response_body = $7, operation_public_id = $8
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`,
		in.scope.principalID, in.scope.routeTpl, in.scope.key, in.fence,
		in.statusCode, string(hdrJSON), in.body, in.operationID,
	)
}

func (m *IdempotencyMiddleware) markPendingPG(ctx context.Context, scope idempScope, fence int64, opID string) {
	_, _ = m.db.ExecContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET state = 'pending_confirmation', operation_public_id = $5
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`,
		scope.principalID, scope.routeTpl, scope.key, fence, opID,
	)
}

func (m *IdempotencyMiddleware) releasePG(ctx context.Context, scope idempScope, fence int64) {
	_, _ = m.db.ExecContext(
		ctx,
		`DELETE FROM platform.idempotency_record
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`,
		scope.principalID, scope.routeTpl, scope.key, fence,
	)
}
