/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK TEST SUPPORT (V.3 role 13)

1. Purpose:
   - Gives every test a real Postgres repository and a unique tenant per test, and provides a test-only double for
     the external control plane (Argo Rollouts, Argo CD, Git host, Prometheus, forensic and flag systems).
2. Invariants:
   - Storage is never doubled: the repository is always the Postgres adapter, skipped when DATABASE_URL is unset.
   - The control-plane double lives only in test code and never touches storage.
   - Zero inline comments below this header.
*/

package tests

import (
	"testing"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
)

func newRepo(t *testing.T) *adapters.PostgresRepositoryAdapter {
	t.Helper()
	return adapters.NewPostgresRepositoryAdapter(openRollbackDB(t))
}

func newTenant() string {
	return "rb-" + uuid.NewString()[:12]
}
