/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> SLO MANAGEMENT BRIDGE (X-03, I-04, I-06, P1-02)

 1. Role:
    - Evaluates SLO error-budget exhaustion and freeze gate (slo-management.budget-gate.port)
      before deployment-orchestrator promotes a FEATURE release.
 2. Invariants:
    - Root index imports only (X-05); zero internal/ imports.
    - Fail-closed when provider is nil, erroring, or kill-switched (I-06); zero retries (X-06).
    - Zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	slomanagement "internal-developer-platform/src/features/slo-management"
)

const (
	sloBridgeIntegrationID = "slo-management-orchestrator-budget-gate"
	defaultSLOHopTimeout   = 2 * time.Second
)

type OrchestratorSLOBridge struct {
	provider   slomanagement.SLOBudgetGateProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorSLOBridge(provider slomanagement.SLOBudgetGateProvider) *OrchestratorSLOBridge {
	return &OrchestratorSLOBridge{provider: provider, hopTimeout: defaultSLOHopTimeout}
}

func (b *OrchestratorSLOBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *OrchestratorSLOBridge) CheckBudgetGate(ctx context.Context, tenantID string, serviceName string, deploymentID string) (slomanagement.BudgetGateDecision, error) {
	fallback := slomanagement.BudgetGateDecision{Allowed: false, ReasonCode: "SLO-BRIDGE-FAILCLOSED", Reason: "slo-management bridge fail-closed"}
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_slo.check_budget_gate", integrationID: sloBridgeIntegrationID,
		operation: "check_deployment_budget_gate", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "slo error budget freeze",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("service.name", serviceName)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (slomanagement.BudgetGateDecision, error) {
		return b.provider.CheckDeploymentBudgetGate(callCtx, slomanagement.BudgetGateRequest{
			TenantID: tenantID, ServiceName: serviceName, DeploymentType: slomanagement.DeploymentTypeFeature,
			DeploymentID: deploymentID, Enforce: true,
		})
	})
}
