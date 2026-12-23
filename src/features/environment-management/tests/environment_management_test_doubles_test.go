/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT TEST-ONLY DOUBLES (V.3 role 14)

 1. Role:
    - Isolates GCP/control-plane doubles (external systems only) strictly within *_test.go;
    storage always uses the real PostgreSQL adapters.
 2. Invariants:
    - Compiled only under `go test`; zero inline comments below this header; <= 30 lines per function.
*/
package tests

import (
	"context"

	"strconv"
	"sync"
	"testing"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	infradb "internal-developer-platform/src/infra/db"
)

var (
	suffixMu    sync.Mutex
	suffixByRun = map[string]string{}
	suffixSalt  = saltFromClock()
)

func saltFromClock() string {
	raw := strconv.FormatInt(time.Now().UnixMicro(), 36)
	return raw[len(raw)-8:]
}

func testSuffix(t *testing.T) string {
	t.Helper()
	suffixMu.Lock()
	defer suffixMu.Unlock()
	s, ok := suffixByRun[t.Name()]
	if !ok {
		s = "-" + suffixSalt + strconv.Itoa(len(suffixByRun))
		suffixByRun[t.Name()] = s
	}
	return s
}

func platformCtx() context.Context {
	return infradb.WithPlatformScope(context.Background())
}

func tenantCtx(tenant string) context.Context {
	return infradb.WithTenantScope(context.Background(), tenant)
}

func newPostgresRegistry(t *testing.T) *adapters.PostgresRegistryAdapter {
	t.Helper()
	return adapters.NewPostgresRegistryAdapter(openRequiredTestDB(t))
}

func newPostgresProjectRepo(t *testing.T) *adapters.PostgresRepositoryAdapter {
	t.Helper()
	return adapters.NewPostgresRepositoryAdapter(openRequiredTestDB(t))
}
