package middlewaretest

import (
	"context"
	"sync"
	"time"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/types"
)

type memoryRecord struct {
	state       string
	fence       int64
	bodyHash    string
	statusCode  int
	headers     map[string]string
	body        []byte
	operationID string
	leaseUntil  time.Time
	expiresAt   time.Time
}

type memoryIdempotencyStore struct {
	mu      sync.Mutex
	records map[string]memoryRecord
}

func NewMemoryIdempotencyMiddleware() *middleware.IdempotencyMiddleware {
	return NewMemoryIdempotencyMiddlewareWithConfig(middleware.CurrentAPIConfig())
}

func NewMemoryIdempotencyMiddlewareWithConfig(apiCfg config.APIConfig) *middleware.IdempotencyMiddleware {
	return middleware.NewIdempotencyMiddlewareWithPort(&memoryIdempotencyStore{
		records: make(map[string]memoryRecord),
	}, apiCfg)
}

func (s *memoryIdempotencyStore) Acquire(_ context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error) {
	key := scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, exists := s.records[key]
	if exists && existing.expiresAt.After(now) && (existing.state != constants.IdempotencyStateInProgress || existing.leaseUntil.After(now)) {
		return toAcquireResult(existing, scope.Fingerprint), nil
	}
	fence := existing.fence + 1
	s.records[key] = memoryRecord{
		state:      constants.IdempotencyStateInProgress,
		fence:      fence,
		bodyHash:   scope.Fingerprint,
		leaseUntil: now.Add(time.Duration(cfg.LeaseSeconds) * time.Second),
		expiresAt:  now.Add(time.Duration(cfg.RetentionSeconds) * time.Second),
	}
	return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeAcquired, Fence: fence}, nil
}

func (s *memoryIdempotencyStore) Complete(_ context.Context, in types.IdempotencyCompleteInput) {
	key := in.Scope.PrincipalID + "|" + in.Scope.RouteTpl + "|" + in.Scope.Key
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.records[key]
	if !ok || cur.fence != in.Fence {
		return
	}
	cur.state = constants.IdempotencyStateCompleted
	cur.statusCode = in.StatusCode
	cur.headers = in.Headers
	cur.body = append([]byte(nil), in.Body...)
	cur.operationID = in.OperationID
	s.records[key] = cur
}

func (s *memoryIdempotencyStore) MarkPending(_ context.Context, scope types.IdempotencyScope, fence int64, opID string) {
	key := scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.records[key]
	if !ok || cur.fence != fence {
		return
	}
	cur.state = constants.IdempotencyStatePendingConfirmation
	cur.operationID = opID
	s.records[key] = cur
}

func (s *memoryIdempotencyStore) Release(_ context.Context, scope types.IdempotencyScope, fence int64) {
	key := scope.PrincipalID + "|" + scope.RouteTpl + "|" + scope.Key
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.records[key]; ok && cur.fence == fence {
		delete(s.records, key)
	}
}

func toAcquireResult(rec memoryRecord, fingerprint string) *types.IdempotencyAcquireResult {
	if rec.bodyHash != fingerprint {
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeReused}
	}
	switch rec.state {
	case constants.IdempotencyStateInProgress:
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomeInProgress}
	case constants.IdempotencyStatePendingConfirmation:
		return &types.IdempotencyAcquireResult{Outcome: types.IdempotencyOutcomePendingConfirmation, OperationID: rec.operationID}
	default:
		return &types.IdempotencyAcquireResult{
			Outcome:    types.IdempotencyOutcomeReplay,
			StatusCode: rec.statusCode,
			Headers:    rec.headers,
			Body:       rec.body,
		}
	}
}
