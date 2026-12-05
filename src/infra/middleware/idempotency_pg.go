/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES STORAGE BACKEND FOR IDEMPOTENCY LEDGER

1. Purpose:
   - Implements fenced acquire, lease expiry takeover, replay lookup, completion persistence, pending_confirmation escalation, and pre-effect release against platform.idempotency_record (AP-41).
2. Invariants:
   - Uses conditional fence checks (WHERE fence = $N) so stale fenced holders cannot overwrite newer execution outcomes.
   - Zero inline comments inside function bodies.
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

type pgAcquireResult struct {
	outcome       pgAcquireOutcome
	fence         int64
	statusCode    int
	headers       map[string]string
	body          []byte
	operationID   string
}

func (m *IdempotencyMiddleware) acquirePG(
	ctx context.Context,
	principalID string,
	routeTpl string,
	key string,
	fp string,
	cfg config.APIIdempotencyConfig,
) (*pgAcquireResult, error) {
	res, err := m.db.ExecContext(
		ctx,
		`INSERT INTO platform.idempotency_record
		 (principal_id, route_template, idempotency_key, fingerprint, state, fence, lease_until, expires_at)
		 VALUES ($1, $2, $3, $4, 'in_progress', 1, NOW() + make_interval(secs => $5), NOW() + make_interval(secs => $6))
		 ON CONFLICT (principal_id, route_template, idempotency_key) DO NOTHING`,
		principalID,
		routeTpl,
		key,
		fp,
		float64(cfg.LeaseSeconds),
		float64(cfg.RetentionSeconds),
	)
	if err != nil {
		return nil, err
	}
	if n, rErr := res.RowsAffected(); rErr == nil && n == 1 {
		return &pgAcquireResult{outcome: pgOutcomeAcquired, fence: 1}, nil
	}

	var storedFP, state, headersRaw, opID string
	var fence int64
	var respStatus sql.NullInt64
	var body []byte
	var leaseUntil, expiresAt time.Time

	row := m.db.QueryRowContext(
		ctx,
		`SELECT fingerprint, state, fence, response_status, response_headers::text, response_body, operation_public_id, lease_until, expires_at
		 FROM platform.idempotency_record
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3`,
		principalID,
		routeTpl,
		key,
	)
	if scanErr := row.Scan(&storedFP, &state, &fence, &respStatus, &headersRaw, &body, &opID, &leaseUntil, &expiresAt); scanErr != nil {
		return nil, scanErr
	}

	now := time.Now().UTC()
	if !expiresAt.After(now) {
		var newFence int64
		takeErr := m.db.QueryRowContext(
			ctx,
			`UPDATE platform.idempotency_record
			 SET fingerprint = $4, state = 'in_progress', fence = fence + 1,
			     response_status = NULL, response_headers = '{}'::jsonb, response_body = NULL,
			     operation_public_id = '', lease_until = NOW() + make_interval(secs => $5),
			     expires_at = NOW() + make_interval(secs => $6)
			 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND expires_at <= NOW()
			 RETURNING fence`,
			principalID,
			routeTpl,
			key,
			fp,
			float64(cfg.LeaseSeconds),
			float64(cfg.RetentionSeconds),
		).Scan(&newFence)
		if takeErr == nil {
			return &pgAcquireResult{outcome: pgOutcomeAcquired, fence: newFence}, nil
		}
		if errors.Is(takeErr, sql.ErrNoRows) {
			return &pgAcquireResult{outcome: pgOutcomeInProgress}, nil
		}
		return nil, takeErr
	}

	if storedFP != fp {
		return &pgAcquireResult{outcome: pgOutcomeReused}, nil
	}
	if state == "completed" {
		hdrs := make(map[string]string)
		if headersRaw != "" {
			_ = json.Unmarshal([]byte(headersRaw), &hdrs)
		}
		status := 200
		if respStatus.Valid {
			status = int(respStatus.Int64)
		}
		return &pgAcquireResult{
			outcome:    pgOutcomeReplay,
			statusCode: status,
			headers:    hdrs,
			body:       body,
		}, nil
	}
	if state == "pending_confirmation" {
		return &pgAcquireResult{
			outcome:     pgOutcomePendingConfirmation,
			operationID: opID,
		}, nil
	}
	if leaseUntil.After(now) {
		return &pgAcquireResult{outcome: pgOutcomeInProgress}, nil
	}
	var newFence int64
	takeErr := m.db.QueryRowContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET fence = fence + 1, lease_until = NOW() + make_interval(secs => $4)
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND state = 'in_progress' AND lease_until <= NOW()
		 RETURNING fence`,
		principalID,
		routeTpl,
		key,
		float64(cfg.LeaseSeconds),
	).Scan(&newFence)
	if takeErr == nil {
		return &pgAcquireResult{outcome: pgOutcomeAcquired, fence: newFence}, nil
	}
	return &pgAcquireResult{outcome: pgOutcomeInProgress}, nil
}

func (m *IdempotencyMiddleware) completePG(
	ctx context.Context,
	principalID string,
	routeTpl string,
	key string,
	fence int64,
	statusCode int,
	headers map[string]string,
	body []byte,
	opID string,
) {
	hdrJSON, _ := json.Marshal(headers)
	if len(hdrJSON) == 0 {
		hdrJSON = []byte("{}")
	}
	_, _ = m.db.ExecContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET state = 'completed', response_status = $5, response_headers = $6::jsonb,
		     response_body = $7, operation_public_id = $8
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`,
		principalID,
		routeTpl,
		key,
		fence,
		statusCode,
		string(hdrJSON),
		body,
		opID,
	)
}

func (m *IdempotencyMiddleware) markPendingPG(ctx context.Context, principalID, routeTpl, key string, fence int64, opID string) {
	_, _ = m.db.ExecContext(
		ctx,
		`UPDATE platform.idempotency_record
		 SET state = 'pending_confirmation', operation_public_id = $5
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`,
		principalID,
		routeTpl,
		key,
		fence,
		opID,
	)
}

func (m *IdempotencyMiddleware) releasePG(ctx context.Context, principalID, routeTpl, key string, fence int64) {
	_, _ = m.db.ExecContext(
		ctx,
		`DELETE FROM platform.idempotency_record
		 WHERE principal_id = $1 AND route_template = $2 AND idempotency_key = $3 AND fence = $4`,
		principalID,
		routeTpl,
		key,
		fence,
	)
}
