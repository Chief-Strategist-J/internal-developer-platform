/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES TEST SUITE (V.3 role 16, P0-01..P0-08)

1. Purpose:
   - Comprehensive test suite verifying FSM transitions, Invariant P0-03 readiness gates, Invariant P0-04 automated aborts, Data Contract v1.2 ledger constraints, and end-to-end progressive canary workflows.
2. Invariants:
   - Zero inline comments below header.
*/

package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/workflows"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-strategies/internal/service"
	"internal-developer-platform/src/shared/errors"
)

func TestRolloutStateMachine_Transitions(t *testing.T) {
	tests := []struct {
		name    string
		from    contracts.RolloutStatus
		to      contracts.RolloutStatus
		allowed bool
	}{
		{"init to routing step", contracts.RolloutStatusInitializing, contracts.RolloutStatusRoutingStep, true},
		{"init to aborted", contracts.RolloutStatusInitializing, contracts.RolloutStatusAborted, true},
		{"init to completed", contracts.RolloutStatusInitializing, contracts.RolloutStatusCompleted, false},
		{"routing to analyzing", contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAnalyzing, true},
		{"routing to aborting", contracts.RolloutStatusRoutingStep, contracts.RolloutStatusAborting, true},
		{"routing to completed", contracts.RolloutStatusRoutingStep, contracts.RolloutStatusCompleted, false},
		{"analyzing to routing next step", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusRoutingStep, true},
		{"analyzing to promoting", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPromoting, true},
		{"analyzing to paused", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusPaused, true},
		{"analyzing to aborting", contracts.RolloutStatusAnalyzing, contracts.RolloutStatusAborting, true},
		{"paused to analyzing", contracts.RolloutStatusPaused, contracts.RolloutStatusAnalyzing, true},
		{"paused to aborting", contracts.RolloutStatusPaused, contracts.RolloutStatusAborting, true},
		{"promoting to completed", contracts.RolloutStatusPromoting, contracts.RolloutStatusCompleted, true},
		{"promoting to aborting", contracts.RolloutStatusPromoting, contracts.RolloutStatusAborting, true},
		{"aborting to aborted", contracts.RolloutStatusAborting, contracts.RolloutStatusAborted, true},
		{"completed is terminal", contracts.RolloutStatusCompleted, contracts.RolloutStatusAnalyzing, false},
		{"aborted is terminal", contracts.RolloutStatusAborted, contracts.RolloutStatusRoutingStep, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := machines.ValidateTransition(tt.from, tt.to)
			if tt.allowed && err != nil {
				t.Fatalf("expected transition %s -> %s to be allowed, got error: %v", tt.from, tt.to, err)
			}
			if !tt.allowed && err == nil {
				t.Fatalf("expected transition %s -> %s to be rejected, got nil", tt.from, tt.to)
			}
		})
	}
}

func TestInvariantP03_PrePodTrafficShift(t *testing.T) {
	healthyReport := contracts.PodHealthReport{
		ReplicasDesired: 2,
		ReplicasReady:   2,
		SidecarInjected: true,
		SidecarHealthy:  true,
	}
	if err := rules.ValidateCanaryReadiness(healthyReport); err != nil {
		t.Fatalf("expected healthy report to pass, got: %v", err)
	}

	unreadyReport := contracts.PodHealthReport{
		ReplicasDesired: 2,
		ReplicasReady:   1,
		SidecarInjected: true,
		SidecarHealthy:  true,
	}
	if err := rules.ValidateCanaryReadiness(unreadyReport); err == nil {
		t.Fatal("expected unready replicas to fail Invariant P0-03")
	}

	missingSidecar := contracts.PodHealthReport{
		ReplicasDesired: 2,
		ReplicasReady:   2,
		SidecarInjected: false,
		SidecarHealthy:  false,
	}
	if err := rules.ValidateCanaryReadiness(missingSidecar); err == nil {
		t.Fatal("expected missing sidecar proxy to fail Invariant P0-03")
	}
}

func TestMetricAnalysis_Evaluation(t *testing.T) {
	samplesPass := []float64{0.1, 0.2, 0.15}
	verdict, val, err := rules.EvaluateMetricThreshold(samplesPass, 0.5, 3)
	if err != nil || verdict != contracts.AnalysisVerdictPass {
		t.Fatalf("expected pass, got verdict=%s avg=%.2f err=%v", verdict, val, err)
	}

	samplesFail := []float64{0.8, 0.9, 0.7}
	verdict, val, err = rules.EvaluateMetricThreshold(samplesFail, 0.5, 3)
	if err != nil || verdict != contracts.AnalysisVerdictFail {
		t.Fatalf("expected fail, got verdict=%s avg=%.2f err=%v", verdict, val, err)
	}

	samplesInconclusive := []float64{0.1}
	verdict, _, err = rules.EvaluateMetricThreshold(samplesInconclusive, 0.5, 3)
	if err == nil || verdict != contracts.AnalysisVerdictInconclusive {
		t.Fatalf("expected inconclusive error, got verdict=%s err=%v", verdict, err)
	}
}

func TestExpandContract_BreakingMigration(t *testing.T) {
	if err := rules.ValidateExpandContractMigration("ADD COLUMN email VARCHAR(255)"); err != nil {
		t.Fatalf("expected backward-compatible migration to pass, got: %v", err)
	}
	if err := rules.ValidateExpandContractMigration("ALTER TABLE users DROP COLUMN phone"); err == nil {
		t.Fatal("expected drop column migration to be blocked by Case 04 check")
	}
	if err := rules.ValidateExpandContractMigration("ALTER TABLE orders RENAME COLUMN amt TO total"); err == nil {
		t.Fatal("expected rename column migration to be blocked by Case 04 check")
	}
}

func TestCanaryRolloutWorkflow_EndToEnd(t *testing.T) {
	ctx := context.Background()
	tenantID := newTenant("tenant-alpha")
	repo := newRepo(t)
	traffic := newTrafficDouble()
	orchestrator := newOrchestratorDouble()
	analysis := newAnalysisDouble()
	drGuard := newDRGuardDouble()

	planID, planPublicID := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID:               planID,
		PublicID:         planPublicID,
		TenantID:         tenantID,
		Name:             "canary-three-step",
		StrategyType:     contracts.StrategyTypeCanary,
		FailureThreshold: 1.0,
		CorrelationID:    "corr-123",
		Version:          1,
		Steps: []contracts.CanaryStep{
			{StepIndex: 0, WeightPct: 10, PauseDuration: 1 * time.Second},
			{StepIndex: 1, WeightPct: 25, PauseDuration: 1 * time.Second},
			{StepIndex: 2, WeightPct: 50, PauseDuration: 1 * time.Second},
		},
	}
	if err := repo.CreatePlan(ctx, plan); err != nil {
		t.Fatalf("failed to create plan: %v", err)
	}

	analysis.SetMetricSamples(tenantID, "workload-payment", "sum(rate(http_requests_total{status=~'5..'}[1m])) / sum(rate(http_requests_total[1m])) * 100", []float64{0.2, 0.1})

	wf := workflows.NewCanaryRolloutWorkflow(traffic, orchestrator, analysis, repo, drGuard)

	execID, execPublicID := newExecIDs()
	exec := contracts.RolloutExecution{
		ID:               execID,
		PublicID:         execPublicID,
		TenantID:         tenantID,
		PlanID:           plan.ID,
		WorkloadID:       "workload-payment",
		TargetImage:      "gcr.io/payment:v2.0.0",
		Status:           contracts.RolloutStatusInitializing,
		CurrentStepIndex: 0,
		CurrentWeightPct: 0,
		CorrelationID:    "corr-123",
		Version:          1,
	}
	if err := repo.CreateExecution(ctx, exec); err != nil {
		t.Fatalf("failed to create execution: %v", err)
	}

	baseNow := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	if err := wf.ExecuteStepProgression(ctx, tenantID, exec.ID, baseNow); err != nil {
		t.Fatalf("step 0 progression failed: %v", err)
	}
	w0, _ := traffic.GetTrafficWeight(ctx, tenantID, "workload-payment")
	if w0 != 10 {
		t.Fatalf("expected step 0 weight 10, got %d", w0)
	}

	if err := wf.ExecuteStepProgression(ctx, tenantID, exec.ID, baseNow.Add(1*time.Second)); err != nil {
		t.Fatalf("step 1 progression failed: %v", err)
	}
	w1, _ := traffic.GetTrafficWeight(ctx, tenantID, "workload-payment")
	if w1 != 25 {
		t.Fatalf("expected step 1 weight 25, got %d", w1)
	}

	if err := wf.ExecuteStepProgression(ctx, tenantID, exec.ID, baseNow.Add(2*time.Second)); err != nil {
		t.Fatalf("final step 2 and promotion progression failed: %v", err)
	}

	finalExec, err := repo.GetExecution(ctx, tenantID, exec.ID)
	if err != nil {
		t.Fatalf("failed to get final execution: %v", err)
	}
	if finalExec.Status != contracts.RolloutStatusCompleted {
		t.Fatalf("expected status %s, got %s", contracts.RolloutStatusCompleted, finalExec.Status)
	}
	finalWeight, _ := traffic.GetTrafficWeight(ctx, tenantID, "workload-payment")
	if finalWeight != 0 {
		t.Fatalf("expected canary mesh weight to be zeroed after promotion, got %d", finalWeight)
	}
}

func TestCanaryRolloutWorkflow_AutomatedAbort(t *testing.T) {
	ctx := context.Background()
	tenantID := newTenant("tenant-beta")
	repo := newRepo(t)
	traffic := newTrafficDouble()
	orchestrator := newOrchestratorDouble()
	analysis := newAnalysisDouble()
	drGuard := newDRGuardDouble()

	planID, planPublicID := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID:               planID,
		PublicID:         planPublicID,
		TenantID:         tenantID,
		Name:             "canary-abort-test",
		StrategyType:     contracts.StrategyTypeCanary,
		FailureThreshold: 0.5,
		Version:          1,
		Steps: []contracts.CanaryStep{
			{StepIndex: 0, WeightPct: 20, PauseDuration: 1 * time.Second},
		},
	}
	_ = repo.CreatePlan(ctx, plan)

	analysis.SetMetricSamples(tenantID, "workload-order", "sum(rate(http_requests_total{status=~'5..'}[1m])) / sum(rate(http_requests_total[1m])) * 100", []float64{2.5, 3.1})

	svc := service.NewDeploymentStrategiesService(repo, traffic, orchestrator, analysis, drGuard)
	exec, err := svc.StartRollout(ctx, contracts.StartRolloutInput{
		TenantID:    tenantID,
		PlanID:      plan.ID,
		WorkloadID:  "workload-order",
		TargetImage: "gcr.io/order:v2.1.0-buggy",
	})
	if err != nil {
		t.Fatalf("failed to start rollout: %v", err)
	}
	if exec.Status != contracts.RolloutStatusAborted {
		t.Fatalf("expected status %s due to metric breach, got %s", contracts.RolloutStatusAborted, exec.Status)
	}
	weight, _ := traffic.GetTrafficWeight(ctx, tenantID, "workload-order")
	if weight != 0 {
		t.Fatalf("expected mesh weight 0 after abort, got %d", weight)
	}
}

func TestCanaryRolloutWorkflow_DRFencingAbortsRollout(t *testing.T) {
	ctx := context.Background()
	tenantID := newTenant("tenant-dr")
	repo := newRepo(t)
	traffic := newTrafficDouble()
	orchestrator := newOrchestratorDouble()
	analysis := newAnalysisDouble()
	drGuard := newDRGuardDouble()
	drGuard.SetWorkloadFenced(tenantID, "workload-fenced", true)

	planID, planPublicID := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID:               planID,
		PublicID:         planPublicID,
		TenantID:         tenantID,
		Name:             "canary-fenced-test",
		StrategyType:     contracts.StrategyTypeCanary,
		FailureThreshold: 1.0,
		Version:          1,
		Steps: []contracts.CanaryStep{
			{StepIndex: 0, WeightPct: 15, PauseDuration: 1 * time.Second},
		},
	}
	_ = repo.CreatePlan(ctx, plan)

	wf := workflows.NewCanaryRolloutWorkflow(traffic, orchestrator, analysis, repo, drGuard)

	execID, execPublicID := newExecIDs()
	exec := contracts.RolloutExecution{
		ID:               execID,
		PublicID:         execPublicID,
		TenantID:         tenantID,
		PlanID:           plan.ID,
		WorkloadID:       "workload-fenced",
		TargetImage:      "gcr.io/fenced:v1.0.0",
		Status:           contracts.RolloutStatusInitializing,
		CurrentStepIndex: 0,
		CurrentWeightPct: 0,
		Version:          1,
	}
	_ = repo.CreateExecution(ctx, exec)

	err := wf.ExecuteStepProgression(ctx, tenantID, exec.ID, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatalf("expected step progression to fail due to DR fencing, but got nil")
	}

	updatedExec, _ := repo.GetExecution(ctx, tenantID, exec.ID)
	if updatedExec.Status != contracts.RolloutStatusAborted {
		t.Fatalf("expected status ABORTED, got %s", updatedExec.Status)
	}

	w, _ := traffic.GetTrafficWeight(ctx, tenantID, "workload-fenced")
	if w != 0 {
		t.Fatalf("expected traffic weight to be zeroed under DR fencing, got %d", w)
	}
}

func TestCanaryRolloutWorkflow_NilDRGuardFailsClosed(t *testing.T) {
	ctx := context.Background()
	tenantID := newTenant("tenant-nil-dr")
	repo := newRepo(t)
	traffic := newTrafficDouble()
	orchestrator := newOrchestratorDouble()
	analysis := newAnalysisDouble()

	planID, planPublicID := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID:               planID,
		PublicID:         planPublicID,
		TenantID:         tenantID,
		Name:             "canary-nil-dr",
		StrategyType:     contracts.StrategyTypeCanary,
		FailureThreshold: 1.0,
		Version:          1,
		Steps: []contracts.CanaryStep{
			{StepIndex: 0, WeightPct: 10, PauseDuration: 1 * time.Second},
		},
	}
	_ = repo.CreatePlan(ctx, plan)

	wf := workflows.NewCanaryRolloutWorkflow(traffic, orchestrator, analysis, repo, nil)
	execID, execPublicID := newExecIDs()
	exec := contracts.RolloutExecution{
		ID:               execID,
		PublicID:         execPublicID,
		TenantID:         tenantID,
		PlanID:           plan.ID,
		WorkloadID:       "workload-nil-dr",
		TargetImage:      "gcr.io/svc:v1",
		Status:           contracts.RolloutStatusInitializing,
		CurrentStepIndex: 0,
		Version:          1,
	}
	_ = repo.CreateExecution(ctx, exec)

	if err := wf.ExecuteStepProgression(ctx, tenantID, exec.ID, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("expected nil DRGuard to fail closed and abort rollout")
	}
	updatedExec, _ := repo.GetExecution(ctx, tenantID, exec.ID)
	if updatedExec.Status != contracts.RolloutStatusAborted {
		t.Fatalf("expected ABORTED when DRGuard nil, got %s", updatedExec.Status)
	}
}

func TestStartRollout_Case04BreakingMigrationAndTier7MeshGate(t *testing.T) {
	ctx := context.Background()
	tenantID := newTenant("tenant-gates")
	repo := newRepo(t)
	traffic := newTrafficDouble()
	orchestrator := newOrchestratorDouble()
	analysis := newAnalysisDouble()
	drGuard := newDRGuardDouble()

	planID, planPublicID := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID:               planID,
		PublicID:         planPublicID,
		TenantID:         tenantID,
		Name:             "gates-plan",
		StrategyType:     contracts.StrategyTypeCanary,
		FailureThreshold: 1.0,
		Version:          1,
		Steps:            []contracts.CanaryStep{{StepIndex: 0, WeightPct: 10, PauseDuration: time.Second}},
	}
	_ = repo.CreatePlan(ctx, plan)
	svc := service.NewDeploymentStrategiesService(repo, traffic, orchestrator, analysis, drGuard)

	_, err := svc.StartRollout(ctx, contracts.StartRolloutInput{
		TenantID:          tenantID,
		PlanID:            plan.ID,
		WorkloadID:        "svc-mig",
		TargetImage:       "gcr.io/svc:v2",
		MigrationMetadata: "ALTER TABLE orders DROP COLUMN legacy_id",
	})
	if err == nil {
		t.Fatal("expected Case 04 breaking migration to block rollout start")
	}

	traffic.SetMeshHealthy(false)
	_, meshErr := svc.StartRollout(ctx, contracts.StartRolloutInput{
		TenantID:    tenantID,
		PlanID:      plan.ID,
		WorkloadID:  "svc-nomesh",
		TargetImage: "gcr.io/svc:v2",
	})
	appErr, ok := meshErr.(*errors.ApplicationError)
	if !ok || appErr.StatusCode != 409 {
		t.Fatalf("expected 409 Conflict when mesh unhealthy, got %v", meshErr)
	}
}

func TestCanaryRolloutWorkflow_P03AbortDrainAndCase03MinSamples(t *testing.T) {
	ctx := context.Background()
	tenantID := newTenant("tenant-p03")
	repo := newRepo(t)
	traffic := newTrafficDouble()
	orchestrator := newOrchestratorDouble()
	analysis := newAnalysisDouble()
	drGuard := newDRGuardDouble()

	planID, planPublicID := newPlanIDs()
	plan := contracts.RolloutPlan{
		ID:               planID,
		PublicID:         planPublicID,
		TenantID:         tenantID,
		Name:             "p03-plan",
		StrategyType:     contracts.StrategyTypeCanary,
		FailureThreshold: 1.0,
		MinSamples:       5,
		Version:          1,
		Steps:            []contracts.CanaryStep{{StepIndex: 0, WeightPct: 10, PauseDuration: time.Second}},
	}
	if err := repo.CreatePlan(ctx, plan); err != nil {
		t.Fatalf("create plan: %v", err)
	}

	analysis.SetMetricSamples(tenantID, "svc-drain", "sum(rate(http_requests_total{status=~'5..'}[1m])) / sum(rate(http_requests_total[1m])) * 100", []float64{0.1, 0.1})
	analysis.SetMetricSamples(tenantID, "svc-drain", workflows.CanaryDrainRPSQuery, []float64{12.5})

	wf := workflows.NewCanaryRolloutWorkflow(traffic, orchestrator, analysis, repo, drGuard)
	wf.SetPolicy(contracts.CanaryPolicyConfig{
		AbortDrain: 5 * time.Millisecond,
		AbortMax:   20 * time.Millisecond,
		MinSamples: 5,
	})
	execID, execPublicID := newExecIDs()
	exec := contracts.RolloutExecution{
		ID:          execID,
		PublicID:    execPublicID,
		TenantID:    tenantID,
		PlanID:      plan.ID,
		WorkloadID:  "svc-drain",
		TargetImage: "gcr.io/svc-drain:v1",
		Status:      contracts.RolloutStatusInitializing,
		Version:     1,
	}
	if err := repo.CreateExecution(ctx, exec); err != nil {
		t.Fatalf("create execution: %v", err)
	}

	err := wf.ExecuteStepProgression(ctx, tenantID, exec.ID, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("expected Case 03 minSamples=5 with 2 samples to fail as inconclusive")
	}
	updated, _ := repo.GetExecution(ctx, tenantID, exec.ID)
	if updated.Status != contracts.RolloutStatusAborting {
		t.Fatalf("expected status ABORTING while canary RPS > 0 past abortMax, got %s", updated.Status)
	}
}

func TestListPlans_ReturnsOnlyTheCallersPlans(t *testing.T) {
	ctx := context.Background()
	repo := newRepo(t)
	steps := []contracts.CanaryStep{{StepIndex: 0, WeightPct: 10, PauseDuration: time.Second}}
	tenants := []string{newTenant("tenant-a"), newTenant("tenant-b")}
	planIDs := make([]string, len(tenants))
	for i, tenant := range tenants {
		id, publicID := newPlanIDs()
		planIDs[i] = id
		plan := contracts.RolloutPlan{ID: id, PublicID: publicID, TenantID: tenant, Name: tenant, StrategyType: contracts.StrategyTypeCanary, FailureThreshold: 1.0, Version: 1, Steps: steps}
		if err := repo.CreatePlan(ctx, plan); err != nil {
			t.Fatal(err)
		}
	}
	svc := service.NewDeploymentStrategiesService(repo, newTrafficDouble(), newOrchestratorDouble(), newAnalysisDouble(), newDRGuardDouble())
	plans, err := svc.ListPlans(ctx, tenants[0])
	if err != nil || len(plans) != 1 || plans[0].ID != planIDs[0] {
		t.Fatalf("want only the first tenant plan, got %+v err %v", plans, err)
	}
}

type recordingRepoDouble struct {
	ports.RepositoryPort
	plan     *contracts.RolloutPlan
	exec     *contracts.RolloutExecution
	analyses []contracts.RolloutAnalysisRun
}

func (r *recordingRepoDouble) GetPlan(context.Context, string, string) (*contracts.RolloutPlan, error) {
	return r.plan, nil
}

func (r *recordingRepoDouble) GetExecution(context.Context, string, string) (*contracts.RolloutExecution, error) {
	return r.exec, nil
}

func (r *recordingRepoDouble) UpdateExecutionStatus(_ context.Context, upd contracts.ExecutionStatusUpdate) error {
	r.exec.Status = upd.Status
	r.exec.CurrentStepIndex = upd.StepIndex
	r.exec.CurrentWeightPct = upd.WeightPct
	return nil
}

func (r *recordingRepoDouble) RecordAnalysisRun(_ context.Context, run contracts.RolloutAnalysisRun) error {
	r.analyses = append(r.analyses, run)
	return nil
}

func TestCanaryRolloutWorkflow_DeterministicAnalysisTimestamp(t *testing.T) {
	ctx := context.Background()
	fixedNow := time.Date(2026, 12, 19, 15, 30, 0, 123456000, time.UTC)
	repo := &recordingRepoDouble{
		plan: &contracts.RolloutPlan{
			ID: "plan-1", TenantID: "t1", StrategyType: contracts.StrategyTypeCanary, FailureThreshold: 1.0,
			Steps: []contracts.CanaryStep{{StepIndex: 0, WeightPct: 10}, {StepIndex: 1, WeightPct: 100}},
		},
		exec: &contracts.RolloutExecution{
			ID: "exec-1", TenantID: "t1", PlanID: "plan-1", WorkloadID: "svc-a",
			Status: contracts.RolloutStatusInitializing, Version: 1, CorrelationID: "corr-1",
		},
	}
	analysis := newAnalysisDouble()
	analysis.SetMetricSamples("t1", "svc-a", "sum(rate(http_requests_total{status=~'5..'}[1m])) / sum(rate(http_requests_total[1m])) * 100", []float64{0.1, 0.2})

	wf := workflows.NewCanaryRolloutWorkflow(newTrafficDouble(), newOrchestratorDouble(), analysis, repo, newDRGuardDouble())
	if err := wf.ExecuteStepProgression(ctx, "t1", "exec-1", fixedNow); err != nil {
		t.Fatalf("unexpected step error: %v", err)
	}
	if len(repo.analyses) != 1 {
		t.Fatalf("expected 1 recorded analysis run, got %d", len(repo.analyses))
	}
	got := repo.analyses[0]
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", "exec-1", 3, fixedNow.UTC().UnixNano())))
	wantID := "danly_" + hex.EncodeToString(sum[:13])
	if got.ID != wantID || got.PublicID != wantID || !got.CreatedAt.Equal(fixedNow) {
		t.Fatalf("unexpected deterministic analysis metadata: id=%s pub=%s createdAt=%v", got.ID, got.PublicID, got.CreatedAt)
	}
}
