/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STRATEGIES DEPLOY RUN LINK, CATALOG DEFAULTS AND SEED MIGRATION TESTS (V.3 role 13, DS-01..DS-04)

1. Purpose: verifies deploy-run derivation of workload and image, plan replicas defaults from the catalog, and the idempotent seed migration.
2. Invariants: two tenants own distinct runs; zero inline comments below this header.
*/

package tests

import (
	"context"
	stderrors "errors"
	"os"
	"strings"
	"testing"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/deployment-strategies/internal/service"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	linkRunID        = "drun_00000000000000000000000001"
	seedMigrationUp  = "../database/migrations/20261215135000_seed_strategy_catalog.up.sql"
	seedMigrationDwn = "../database/migrations/20261215135000_seed_strategy_catalog.down.sql"
	seedKeyCanary    = "'canary'"
)

type linkRuns map[string]map[string]contracts.DeployRunSummary

func (l linkRuns) GetRunSummary(_ context.Context, tenantID, runID string) (contracts.DeployRunSummary, bool, error) {
	run, ok := l[tenantID][runID]
	return run, ok, nil
}

type catalogRepo struct {
	*adapters.MemoryRepositoryAdapter
	entries []contracts.CatalogEntry
}

func (c catalogRepo) ListCatalog(context.Context) ([]contracts.CatalogEntry, error) {
	return c.entries, nil
}

func linkService(repo *adapters.MemoryRepositoryAdapter) *service.DeploymentStrategiesService {
	return service.NewDeploymentStrategiesService(repo, adapters.NewFakeTrafficAdapter(), adapters.NewFakeOrchestratorAdapter(), adapters.NewFakeAnalysisAdapter(), adapters.NewFakeDRGuardAdapter())
}

func linkSummary() contracts.DeployRunSummary {
	return contracts.DeployRunSummary{RunID: linkRunID, ServiceName: "orders", ImageRepository: "reg/orders", ImageDigest: "sha256:abc", Status: "READY"}
}

func ruleIDOf(t *testing.T, err error) string {
	t.Helper()
	var appErr *sharederrors.ApplicationError
	if !stderrors.As(err, &appErr) {
		t.Fatalf("expected an application error, got %v", err)
	}
	return appErr.RuleID
}

func TestDS01_UnknownOrCrossTenantRunIsRejected(t *testing.T) {
	ctx := context.Background()
	svc := linkService(adapters.NewMemoryRepositoryAdapter())
	svc.SetDeployRunLookup(linkRuns{"tenant-a": {linkRunID: linkSummary()}})
	for _, tenant := range []string{"tenant-b", "tenant-a"} {
		_, err := svc.StartRollout(ctx, contracts.StartRolloutInput{TenantID: tenant, PlanID: "plan-x", DeployRunID: "drun_00000000000000000000000009"})
		if got := ruleIDOf(t, err); got != contracts.RuleIDDS01 {
			t.Fatalf("tenant %s rule %s", tenant, got)
		}
	}
	_, err := svc.StartRollout(ctx, contracts.StartRolloutInput{TenantID: "tenant-b", PlanID: "plan-x", DeployRunID: linkRunID})
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS01 {
		t.Fatalf("cross tenant rule %s", got)
	}
}

func TestDS01_DerivesWorkloadAndImageFromRun(t *testing.T) {
	out, err := contracts.ApplyRunToStart(contracts.StartRolloutInput{}, linkSummary())
	if err != nil || out.WorkloadID != "orders" || out.TargetImage != "reg/orders@sha256:abc" || out.DeployRunID != linkRunID {
		t.Fatalf("unexpected derivation: %+v %v", out, err)
	}
}

func TestDS02_TypedValuesMustMatchRun(t *testing.T) {
	_, err := contracts.ApplyRunToStart(contracts.StartRolloutInput{WorkloadID: "other"}, linkSummary())
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS02 {
		t.Fatalf("rule %s", got)
	}
	_, err = contracts.ApplyRunToStart(contracts.StartRolloutInput{TargetImage: "reg/orders@sha256:zzz"}, linkSummary())
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS02 {
		t.Fatalf("rule %s", got)
	}
}

func TestDS02_FailedRunCannotBeRolledOut(t *testing.T) {
	run := linkSummary()
	run.Status = contracts.DeployRunStatusFailed
	_, err := contracts.ApplyRunToStart(contracts.StartRolloutInput{}, run)
	if got := ruleIDOf(t, err); got != contracts.RuleIDDS01 {
		t.Fatalf("rule %s", got)
	}
}

func TestDS_PlanReplicasDefaultFromCatalog(t *testing.T) {
	ctx := context.Background()
	entries := []contracts.CatalogEntry{{Key: "canary", PlanStrategyType: string(contracts.StrategyTypeCanary), Parameters: map[string]any{contracts.CatalogDefaultReplicasKey: float64(3)}}}
	repo := catalogRepo{MemoryRepositoryAdapter: adapters.NewMemoryRepositoryAdapter(), entries: entries}
	svc := service.NewDeploymentStrategiesService(repo, adapters.NewFakeTrafficAdapter(), adapters.NewFakeOrchestratorAdapter(), adapters.NewFakeAnalysisAdapter(), adapters.NewFakeDRGuardAdapter())
	steps := []contracts.CanaryStep{{StepIndex: 0, WeightPct: 10}}
	plan := contracts.RolloutPlan{TenantID: "tenant-a", Name: "p", StrategyType: contracts.StrategyTypeCanary, Steps: steps}
	if err := svc.CreatePlan(ctx, &plan); err != nil || plan.Replicas != 3 {
		t.Fatalf("catalog default not applied: %d %v", plan.Replicas, err)
	}
	explicit := contracts.RolloutPlan{TenantID: "tenant-b", Name: "q", StrategyType: contracts.StrategyTypeCanary, Steps: steps, Replicas: 5}
	if err := svc.CreatePlan(ctx, &explicit); err != nil || explicit.Replicas != 5 {
		t.Fatalf("explicit replicas overridden: %d %v", explicit.Replicas, err)
	}
	invalid := contracts.RolloutPlan{TenantID: "tenant-a", Name: "r", StrategyType: contracts.StrategyTypeCanary, Steps: steps, Replicas: -1}
	if err := svc.CreatePlan(ctx, &invalid); err == nil {
		t.Fatal("negative replicas must be rejected")
	}
}

func TestDS_CatalogKeyMapsPlanKind(t *testing.T) {
	entries := []contracts.CatalogEntry{{Key: "blue-green", PlanStrategyType: string(contracts.StrategyTypeBlueGreen)}}
	if got := contracts.CatalogKey(entries, contracts.StrategyTypeBlueGreen); got != "blue-green" {
		t.Fatalf("key %q", got)
	}
	if got := contracts.CatalogKey(entries, contracts.StrategyTypeCanary); got != "" {
		t.Fatalf("unmapped kind must give empty key, got %q", got)
	}
}

func TestDS_SeedMigrationIsIdempotentAndDownDeletesOnlySeededKeys(t *testing.T) {
	up, err := os.ReadFile(seedMigrationUp)
	if err != nil {
		t.Fatal(err)
	}
	down, err := os.ReadFile(seedMigrationDwn)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(up), "ON CONFLICT (key) DO NOTHING") {
		t.Fatal("seed must be idempotent on the natural key")
	}
	if !strings.Contains(string(down), seedKeyCanary) || strings.Contains(strings.ToUpper(string(down)), "TRUNCATE") || strings.Contains(strings.ToUpper(string(down)), "DROP") {
		t.Fatal("down must delete only the seeded keys")
	}
}
