/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR LINKS WIRING (V.3 role 15, X-03, X-05)

 1. Role:
    - Adapts the root StrategyPlanBridge to the feature port and exposes the DeployRunProvider consumed
    by the strategies and rollback bridges (run summary by id, previous READY run of the same service and environment).
 2. Invariants:
    - The provider is tenant-scoped through the repository; a run of another tenant is never found.
    - Zero inline comments below this header.
*/
package deploymentorchestrator

import (
	"context"
	"internal-developer-platform/src/infra/observability/instrument"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
)

type strategyPlanPort struct {
	bridge StrategyPlanBridge
}

func (p *strategyPlanPort) GetPlan(ctx context.Context, tenantID, planID string) (contracts.StrategyPlanRef, bool, error) {
	var plan StrategyPlan
	var found bool
	err := instrument.Span(ctx, "deployment-orchestrator.adapter.get_strategy_plan", func(ctx context.Context) (callErr error) {
		plan, found, callErr = p.bridge.GetPlan(ctx, tenantID, planID)
		return callErr
	})
	return contracts.StrategyPlanRef{ID: plan.ID, Name: plan.Name, StrategyType: plan.StrategyType, Strategy: plan.Strategy, Replicas: plan.Replicas}, found, err
}

func wireStrategyPlans(svc *service.DeploymentOrchestratorService, deps ModuleDeps) {
	if deps.StrategyPlans != nil {
		svc.WithStrategyPlans(&strategyPlanPort{bridge: deps.StrategyPlans})
	}
}

type deployRunProvider struct {
	svc *service.DeploymentOrchestratorService
}

func toRunSummary(run *contracts.DeploymentRun) (DeployRunSummary, bool) {
	if run == nil {
		return DeployRunSummary{}, false
	}
	return DeployRunSummary{
		RunID: run.ID, ServiceName: run.ServiceName, Environment: run.Environment, Namespace: run.Namespace,
		ImageRepository: run.ImageRepository, ImageDigest: run.ImageDigest, CommitSHA: run.CommitSHA,
		Ref: run.Ref, Status: string(run.Status),
	}, true
}

func (p *deployRunProvider) GetRunSummary(ctx context.Context, tenantID, runID string) (DeployRunSummary, bool, error) {
	run, err := p.svc.LookupRun(ctx, tenantID, runID)
	summary, found := toRunSummary(run)
	return summary, found, err
}

func (p *deployRunProvider) PreviousReadyRun(ctx context.Context, tenantID, runID string) (DeployRunSummary, bool, error) {
	run, err := p.svc.PreviousReadyRun(ctx, tenantID, runID)
	summary, found := toRunSummary(run)
	return summary, found, err
}

func (m *DeploymentOrchestratorModule) RunProvider() DeployRunProvider {
	return &deployRunProvider{svc: m.svc}
}
