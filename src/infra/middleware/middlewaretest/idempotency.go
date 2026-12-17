package middlewaretest

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/types"
)

const (
	envTestDatabaseURL = "TEST_DATABASE_URL"
	envDatabaseURL     = "DATABASE_URL"
	driverPostgres     = "postgres"
	msgNoDatabase      = "middlewaretest: idempotency uses the real Postgres store; set %s or %s (see scripts/test) and apply the migrations"
)

var (
	sharedOnce sync.Once
	sharedDB   *sql.DB
	sharedErr  error
)

func openSharedDB() (*sql.DB, error) {
	sharedOnce.Do(func() {
		dsn := config.TestDatabaseURL()
		if dsn == "" {
			sharedErr = fmt.Errorf(msgNoDatabase, envTestDatabaseURL, envDatabaseURL)
			return
		}
		connector, err := pq.NewConnector(dsn)
		if err != nil {
			sharedErr = err
			return
		}
		sharedDB = sql.OpenDB(connector)
		sharedErr = sharedDB.Ping()
	})
	return sharedDB, sharedErr
}

func NewIdempotencyMiddleware() *middleware.IdempotencyMiddleware {
	return NewIdempotencyMiddlewareWithConfig(middleware.CurrentAPIConfig())
}

func NewIdempotencyMiddlewareWithConfig(apiCfg config.APIConfig) *middleware.IdempotencyMiddleware {
	handle, err := openSharedDB()
	if err != nil {
		panic(err)
	}
	store := &isolatedStore{inner: db.NewPostgresIdempotencyStore(handle), prefix: fmt.Sprintf("%d-%d-", time.Now().UnixNano(), instanceSeq.Add(1))}
	return middleware.NewIdempotencyMiddlewareWithPort(store, apiCfg)
}

var instanceSeq atomic.Int64

type isolatedStore struct {
	inner  middleware.IdempotencyStorePort
	prefix string
}

func (s *isolatedStore) scoped(scope types.IdempotencyScope) types.IdempotencyScope {
	scope.Key = s.prefix + scope.Key
	return scope
}

func (s *isolatedStore) Acquire(ctx context.Context, scope types.IdempotencyScope, cfg config.APIIdempotencyConfig) (*types.IdempotencyAcquireResult, error) {
	return s.inner.Acquire(ctx, s.scoped(scope), cfg)
}

func (s *isolatedStore) Complete(ctx context.Context, in types.IdempotencyCompleteInput) {
	in.Scope = s.scoped(in.Scope)
	s.inner.Complete(ctx, in)
}

func (s *isolatedStore) MarkPending(ctx context.Context, scope types.IdempotencyScope, fence int64, opID string) {
	s.inner.MarkPending(ctx, s.scoped(scope), fence, opID)
}

func (s *isolatedStore) Release(ctx context.Context, scope types.IdempotencyScope, fence int64) {
	s.inner.Release(ctx, s.scoped(scope), fence)
}
