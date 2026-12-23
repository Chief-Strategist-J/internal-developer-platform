/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES TEST SUPPORT (V.3 role 16)

1. Purpose:
   - Gives every test a real Postgres repository with unique identifiers per test, and test-only doubles for the
     external systems (service mesh, orchestrator, Prometheus, DR guard).
2. Invariants:
   - Storage is never doubled: the repository is always the Postgres adapter, skipped when DATABASE_URL is unset.
   - The doubles live only in test code and never touch storage.
   - Zero inline comments below this header.
*/

package tests

import (
	"database/sql"

	"os"
	"strings"

	"testing"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/adapters"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		t.Skipf("database unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newRepo(t *testing.T) *adapters.PostgresRepositoryAdapter {
	t.Helper()
	return adapters.NewPostgresRepositoryAdapter(openDatabase(t))
}

func hex26() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")[:26]
}

func newTenant(prefix string) string {
	return prefix + "-" + hex26()[:12]
}

func newPlanIDs() (string, string) {
	return "plan-" + hex26(), "dplan_" + hex26()
}

func newExecIDs() (string, string) {
	return "exec-" + hex26(), "dexec_" + hex26()
}
