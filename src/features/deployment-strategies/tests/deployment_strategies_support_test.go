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
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/adapters"
	"internal-developer-platform/src/shared/errors"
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

type trafficDouble struct {
	mu          sync.RWMutex
	weights     map[string]int
	meshHealthy bool
}

func newTrafficDouble() *trafficDouble {
	return &trafficDouble{weights: map[string]int{}, meshHealthy: true}
}

func (f *trafficDouble) SetMeshHealthy(healthy bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meshHealthy = healthy
}

func (f *trafficDouble) CheckMeshHealth(context.Context, string, string) error {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if !f.meshHealthy {
		return errors.NewConflictError("cloud service mesh unavailable or unhealthy: no fallback")
	}
	return nil
}

func (f *trafficDouble) SetTrafficWeight(_ context.Context, tenantID, workloadID string, weightPct int) error {
	if weightPct < 0 || weightPct > 100 {
		return errors.NewValidationError(fmt.Sprintf("invalid mesh weight %d: must be between 0 and 100", weightPct))
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.weights[tenantID+":"+workloadID] = weightPct
	return nil
}

func (f *trafficDouble) GetTrafficWeight(_ context.Context, tenantID, workloadID string) (int, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	w, ok := f.weights[tenantID+":"+workloadID]
	if !ok {
		return 0, errors.NewNotFoundError("traffic route not initialized for workload")
	}
	return w, nil
}

type orchestratorDouble struct{}

func newOrchestratorDouble() *orchestratorDouble {
	return &orchestratorDouble{}
}

func (f *orchestratorDouble) GetCanaryHealth(context.Context, string, string) (contracts.PodHealthReport, error) {
	return contracts.PodHealthReport{ReplicasDesired: 1, ReplicasReady: 1, SidecarInjected: true, SidecarHealthy: true}, nil
}

func (f *orchestratorDouble) ScaleCanaryReplicas(_ context.Context, _, _ string, replicas int) error {
	if replicas < 0 {
		return errors.NewValidationError("replicas cannot be negative")
	}
	return nil
}

func (f *orchestratorDouble) PromoteStableRevision(_ context.Context, _, _, targetImage string) error {
	if strings.TrimSpace(targetImage) == "" {
		return errors.NewValidationError("targetImage must not be empty")
	}
	return nil
}

type analysisDouble struct {
	mu      sync.RWMutex
	samples map[string][]float64
}

func newAnalysisDouble() *analysisDouble {
	return &analysisDouble{samples: map[string][]float64{}}
}

func (f *analysisDouble) SetMetricSamples(tenantID, workloadID, metricQuery string, vals []float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.samples[tenantID+":"+workloadID+":"+metricQuery] = append([]float64(nil), vals...)
}

func (f *analysisDouble) QueryMetricSamples(_ context.Context, tenantID, workloadID, metricQuery string, _ time.Duration) ([]float64, error) {
	if strings.TrimSpace(metricQuery) == "" {
		return nil, errors.NewValidationError("metric query must not be empty")
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if vals, ok := f.samples[tenantID+":"+workloadID+":"+metricQuery]; ok {
		return append([]float64(nil), vals...), nil
	}
	if strings.Contains(metricQuery, "canary") && strings.Contains(metricQuery, "istio_requests_total") {
		return []float64{0.0}, nil
	}
	return []float64{0.1, 0.12, 0.11}, nil
}

type drGuardDouble struct {
	mu     sync.RWMutex
	fenced map[string]bool
}

func newDRGuardDouble() *drGuardDouble {
	return &drGuardDouble{fenced: map[string]bool{}}
}

func (f *drGuardDouble) SetWorkloadFenced(tenantID, workloadID string, fenced bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fenced[tenantID+":"+workloadID] = fenced
}

func (f *drGuardDouble) IsWorkloadFenced(_ context.Context, tenantID, workloadID string) (bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.fenced[tenantID+":"+workloadID], nil
}
