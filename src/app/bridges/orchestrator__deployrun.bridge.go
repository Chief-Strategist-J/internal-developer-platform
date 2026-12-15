/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOY RUN <-> STRATEGIES / ROLLBACK / ORCHESTRATOR BRIDGES (X-03, I-04, I-06, I-15)

1. Role:
   - Links deployment runs, rollout executions, rollback events and strategy plans purely through data ids.
   - StrategiesDeployRunBridge and RollbackDeployHistoryBridge read run data from the orchestrator provider;
     OrchestratorStrategyPlanBridge reads plan data from the strategies provider.
2. Invariants:
   - Root index imports only (X-05); providers are resolved lazily because strategies and rollback are built
     before the orchestrator; an unresolved provider fails closed (503).
   - A run of another tenant or another service/environment is never returned (found=false).
   - Zero inline comments below header.
*/

package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
)

const (
	deployRunStrategiesIntegrationID = "deployment-strategies-deploy-run-lookup"
	deployRunRollbackIntegrationID   = "automated-rollback-deploy-history"
	strategyPlanIntegrationID        = "deployment-orchestrator-strategy-plan-lookup"
	defaultDeployRunHopTimeout       = 2 * time.Second
)

type DeployRunProviderFunc func() deploymentorchestrator.DeployRunProvider

type PlanLookupProviderFunc func() deploymentstrategies.PlanLookupProvider

type runLookup struct {
	run   deploymentorchestrator.DeployRunSummary
	found bool
}

func (f DeployRunProviderFunc) resolve() deploymentorchestrator.DeployRunProvider {
	if f == nil {
		return nil
	}
	return f()
}

func deployRunSpec(id, op string, disabled *atomic.Bool, nilProvider bool, attrs ...attribute.KeyValue) bridgeCallSpec {
	return bridgeCallSpec{
		spanName: "bridge." + op, integrationID: id, operation: op, hopTimeout: defaultDeployRunHopTimeout,
		disabled: disabled, providerNil: nilProvider, providerName: "deploy run", attrs: attrs,
	}
}

func getRun(ctx context.Context, p DeployRunProviderFunc, spec func(bool) bridgeCallSpec, tenantID, runID string) (runLookup, error) {
	provider := p.resolve()
	return runBridgeCall(ctx, spec(provider == nil), runLookup{}, func(callCtx context.Context) (runLookup, error) {
		run, found, err := provider.GetRunSummary(callCtx, tenantID, runID)
		return runLookup{run: run, found: found && run.RunID != "" && run.RunID == runID}, err
	})
}

type StrategiesDeployRunBridge struct {
	provider DeployRunProviderFunc
	disabled atomic.Bool
}

func NewStrategiesDeployRunBridge(provider DeployRunProviderFunc) *StrategiesDeployRunBridge {
	return &StrategiesDeployRunBridge{provider: provider}
}

func (b *StrategiesDeployRunBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *StrategiesDeployRunBridge) GetRun(ctx context.Context, tenantID, runID string) (deploymentstrategies.DeployRun, bool, error) {
	spec := func(nilProvider bool) bridgeCallSpec {
		return deployRunSpec(deployRunStrategiesIntegrationID, "deployment_strategies.get_deploy_run", &b.disabled, nilProvider, attribute.String("tenant.id", tenantID))
	}
	res, err := getRun(ctx, b.provider, spec, tenantID, runID)
	if err != nil || !res.found {
		return deploymentstrategies.DeployRun{}, false, err
	}
	r := res.run
	return deploymentstrategies.DeployRun{
		RunID: r.RunID, ServiceName: r.ServiceName, Environment: r.Environment, Namespace: r.Namespace,
		ImageRepository: r.ImageRepository, ImageDigest: r.ImageDigest, CommitSHA: r.CommitSHA, Status: r.Status,
	}, true, nil
}

type RollbackDeployHistoryBridge struct {
	provider DeployRunProviderFunc
	disabled atomic.Bool
}

func NewRollbackDeployHistoryBridge(provider DeployRunProviderFunc) *RollbackDeployHistoryBridge {
	return &RollbackDeployHistoryBridge{provider: provider}
}

func (b *RollbackDeployHistoryBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func toRollbackRun(r deploymentorchestrator.DeployRunSummary) automatedrollback.DeployRun {
	return automatedrollback.DeployRun{
		RunID: r.RunID, ServiceName: r.ServiceName, Environment: r.Environment, ImageRepository: r.ImageRepository,
		ImageDigest: r.ImageDigest, CommitSHA: r.CommitSHA, Ref: r.Ref,
	}
}

func (b *RollbackDeployHistoryBridge) GetRun(ctx context.Context, tenantID, runID string) (automatedrollback.DeployRun, bool, error) {
	spec := func(nilProvider bool) bridgeCallSpec {
		return deployRunSpec(deployRunRollbackIntegrationID, "automated_rollback.get_deploy_run", &b.disabled, nilProvider, attribute.String("tenant.id", tenantID))
	}
	res, err := getRun(ctx, b.provider, spec, tenantID, runID)
	if err != nil || !res.found {
		return automatedrollback.DeployRun{}, false, err
	}
	return toRollbackRun(res.run), true, nil
}

func sameSlot(a, b deploymentorchestrator.DeployRunSummary) bool {
	return a.ServiceName == b.ServiceName && a.Environment == b.Environment
}

func (b *RollbackDeployHistoryBridge) PreviousGoodRun(ctx context.Context, tenantID, runID string) (automatedrollback.DeployRun, bool, error) {
	spec := func(nilProvider bool) bridgeCallSpec {
		return deployRunSpec(deployRunRollbackIntegrationID, "automated_rollback.previous_good_run", &b.disabled, nilProvider, attribute.String("tenant.id", tenantID))
	}
	provider := b.provider.resolve()
	res, err := runBridgeCall(ctx, spec(provider == nil), runLookup{}, func(callCtx context.Context) (runLookup, error) {
		cur, found, err := provider.GetRunSummary(callCtx, tenantID, runID)
		if err != nil || !found {
			return runLookup{}, err
		}
		prev, found, err := provider.PreviousReadyRun(callCtx, tenantID, runID)
		return runLookup{run: prev, found: found && prev.RunID != "" && prev.RunID != runID && sameSlot(cur, prev)}, err
	})
	if err != nil || !res.found {
		return automatedrollback.DeployRun{}, false, err
	}
	return toRollbackRun(res.run), true, nil
}

type OrchestratorStrategyPlanBridge struct {
	provider PlanLookupProviderFunc
	disabled atomic.Bool
}

func NewOrchestratorStrategyPlanBridge(provider PlanLookupProviderFunc) *OrchestratorStrategyPlanBridge {
	return &OrchestratorStrategyPlanBridge{provider: provider}
}

func (b *OrchestratorStrategyPlanBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

type planLookup struct {
	plan  deploymentorchestrator.StrategyPlan
	found bool
}

func (b *OrchestratorStrategyPlanBridge) GetPlan(ctx context.Context, tenantID, planID string) (deploymentorchestrator.StrategyPlan, bool, error) {
	var provider deploymentstrategies.PlanLookupProvider
	if b.provider != nil {
		provider = b.provider()
	}
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_strategies.get_plan", integrationID: strategyPlanIntegrationID, operation: "get_plan",
		hopTimeout: defaultDeployRunHopTimeout, disabled: &b.disabled, providerNil: provider == nil, providerName: "strategy plan",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	res, err := runBridgeCall(ctx, spec, planLookup{}, func(callCtx context.Context) (planLookup, error) {
		plan, found, err := provider.GetPlanSummary(callCtx, tenantID, planID)
		return planLookup{plan: deploymentorchestrator.StrategyPlan{ID: plan.ID, Name: plan.Name, StrategyType: plan.StrategyType, Strategy: plan.Strategy, Replicas: plan.Replicas}, found: found}, err
	})
	return res.plan, res.found, err
}
