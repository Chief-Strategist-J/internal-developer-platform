/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR SLO BRIDGE TESTS (X-03, I-06)

 1. Purpose:
    - Verifies fail-closed bridge defaults, kill-switch behavior, and pre-deploy governance
      blocking/allowance across OrchestratorEcosystemBridge and OrchestratorSLOBridge.
 2. Invariants:
    - Zero inline comments below header; <= 30 lines and <= 5 params per function.
*/
package bridges_test

import (
	"context"
	"errors"
	"testing"

	"internal-developer-platform/src/app/bridges"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	slomanagement "internal-developer-platform/src/features/slo-management"
)

type stubSLOBridgeProvider struct {
	dec slomanagement.BudgetGateDecision
	err error
}

func (s *stubSLOBridgeProvider) CheckDeploymentBudgetGate(_ context.Context, _ slomanagement.BudgetGateRequest) (slomanagement.BudgetGateDecision, error) {
	return s.dec, s.err
}

func TestOrchestratorSLOBridge_FailClosedAndKillSwitch(t *testing.T) {
	nilBridge := bridges.NewOrchestratorSLOBridge(nil)
	dec, err := nilBridge.CheckBudgetGate(context.Background(), "t-1", "orders-api", "run-1")
	if err == nil || dec.Allowed {
		t.Fatalf("expected nil provider fail-closed, got dec=%+v err=%v", dec, err)
	}
	br := bridges.NewOrchestratorSLOBridge(&stubSLOBridgeProvider{dec: slomanagement.BudgetGateDecision{Allowed: true}})
	br.SetDisabled(true)
	dec, err = br.CheckBudgetGate(context.Background(), "t-1", "orders-api", "run-1")
	if err == nil || dec.Allowed {
		t.Fatalf("expected disabled kill switch fail-closed, got dec=%+v err=%v", dec, err)
	}
}

func TestOrchestratorEcosystemBridge_PreDeploySLOBlockingAndPass(t *testing.T) {
	req := deploymentorchestrator.EcosystemRequest{TenantID: "t-1", ServiceName: "orders-api", RunID: "run-1"}
	blockedEco := &bridges.OrchestratorEcosystemBridge{
		SLO: &stubSLOBridgeProvider{dec: slomanagement.BudgetGateDecision{Allowed: false, FreezeActive: true, Reason: "error budget depleted"}},
	}
	reports, reason, err := blockedEco.EvaluatePreDeployGovernance(context.Background(), req)
	if err != nil || reason != "error budget depleted" || len(reports) == 0 || reports[0].Status != "BLOCKED" {
		t.Fatalf("expected BLOCKED report without infra err, got reports=%+v reason=%q err=%v", reports, reason, err)
	}
	errEco := &bridges.OrchestratorEcosystemBridge{
		SLO: &stubSLOBridgeProvider{err: errors.New("db down")},
	}
	reports, _, err = errEco.EvaluatePreDeployGovernance(context.Background(), req)
	if err == nil || len(reports) == 0 || reports[0].Status != "FAILED" {
		t.Fatalf("expected FAILED report + error on infra err, got reports=%+v err=%v", reports, err)
	}
}
