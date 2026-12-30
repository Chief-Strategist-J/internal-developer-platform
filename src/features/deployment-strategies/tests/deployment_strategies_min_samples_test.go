package tests

import (
	"context"
	"testing"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
)

func TestPlanMinSamplesIsStored(t *testing.T) {
	repo := newRepo(t)
	tenant := newTenant("min")
	_, id := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID: id, PublicID: id, TenantID: tenant, Name: id, StrategyType: contracts.StrategyType("CANARY"),
		FailureThreshold: 1, MinSamples: 42, Steps: []contracts.CanaryStep{{WeightPct: 10}}, Version: 1,
	}
	if err := repo.CreatePlan(context.Background(), plan); err != nil {
		t.Fatalf("create plan: %v", err)
	}
	got, err := repo.GetPlan(context.Background(), tenant, id)
	if err != nil {
		t.Fatalf("get plan: %v", err)
	}
	if got.MinSamples != plan.MinSamples {
		t.Fatalf("minSamples = %d, want %d", got.MinSamples, plan.MinSamples)
	}
}
