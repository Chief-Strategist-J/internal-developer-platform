/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TEST SUPPORT (V.3 role 12)

1. Purpose:
   - Gives every test the real Postgres repository, unique tenant and run identifiers per test, and a view of the
     global build queue limited to the test's own tenants so leftover rows from other runs are never claimed.
2. Invariants:
   - Storage is never doubled: the repository is always the Postgres adapter, skipped when DATABASE_URL is unset.
   - The scoped repository only filters the build queue listing; every write and read goes to Postgres.
   - Zero inline comments below this header.
*/

package tests

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/adapters"
)

const queueScanWindow = 5000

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

type scopedRepo struct {
	*adapters.PostgresOrchestratorRepository
	tenantPrefix string
	db           *sql.DB
}

func (s *scopedRepo) ListRunsAwaitingBuild(ctx context.Context, reclaimBefore time.Time, limit int) ([]contracts.DeploymentRun, error) {
	all, err := s.PostgresOrchestratorRepository.ListRunsAwaitingBuild(ctx, reclaimBefore, queueScanWindow)
	if err != nil {
		return nil, err
	}
	mine := make([]contracts.DeploymentRun, 0, len(all))
	for _, run := range all {
		if strings.HasPrefix(run.TenantID, s.tenantPrefix) && len(mine) < limit {
			mine = append(mine, run)
		}
	}
	return mine, nil
}

type doEnv struct {
	db   *sql.DB
	repo *scopedRepo
	tag  string
}

func newEnv(t *testing.T) *doEnv {
	t.Helper()
	db := openDatabase(t)
	tag := strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	env := &doEnv{db: db, tag: tag, repo: &scopedRepo{PostgresOrchestratorRepository: adapters.NewPostgresOrchestratorRepository(db).WithStepResultRetention(720 * time.Hour), tenantPrefix: "do-" + tag[:8] + "-", db: db}}
	t.Cleanup(env.retirePendingRuns)
	return env
}

func (e *doEnv) tenant(name string) string {
	return e.repo.tenantPrefix + name
}

func (e *doEnv) runID(n int) string {
	return fmt.Sprintf("drun_%s%06x", e.tag, n)
}

func (e *doEnv) retirePendingRuns() {
	_, _ = e.db.Exec(`UPDATE deployment_orchestrator.deployment_runs SET status = 'FAILED', failure_reason = 'test cleanup' WHERE tenant_id LIKE $1 AND status = 'PENDING'`, e.repo.tenantPrefix+"%")
}

func (e *doEnv) seedCommitMetadata(t *testing.T, tenant, runID, author, message string) {
	t.Helper()
	_, err := e.db.Exec(`UPDATE deployment_orchestrator.deployment_runs SET commit_author = $1, commit_message = $2 WHERE tenant_id = $3 AND id = $4`, author, message, tenant, runID)
	if err != nil {
		t.Fatalf("seed commit metadata: %v", err)
	}
}

func (e *doEnv) run(tenant string, n int, status contracts.RunStatus, mutate func(*contracts.DeploymentRun)) contracts.DeploymentRun {
	at := time.Now().UTC().Truncate(time.Microsecond).Add(time.Duration(n) * time.Second)
	run := contracts.DeploymentRun{
		ID: e.runID(n), TenantID: tenant, ServiceName: "svc", Namespace: "prod", Environment: "prod",
		ImageRepository: "registry.example/svc", Port: 8080, Replicas: 1, Strategy: "rolling", Status: status,
		BuildMode: contracts.BuildModeLocal, Stages: []contracts.StageResult{}, CreatedAt: at, UpdatedAt: at,
	}
	if mutate != nil {
		mutate(&run)
	}
	return run
}

func sha256Of(n int) string {
	return fmt.Sprintf("sha256:%064x", n)
}
