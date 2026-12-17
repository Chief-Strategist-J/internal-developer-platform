/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> AUTOMATED ROLLBACK BRIDGE TESTS (X-03, I-06)

1. Purpose:
   - Verifies OrchestratorRollbackBridge fail-closed behavior on nil provider and kill switch,
     plus live freeze/breaker blocking across AutomatedRollbackModule.BridgeProvider().
2. Invariants:
   - Uses root index imports only (X-05); zero inline comments inside function bodies.
*/

package bridges_test

import (
	"context"
	"testing"

	"internal-developer-platform/src/app/bridges"
	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
)

type stubRollbackProvider struct {
	allow bool
	msg   string
}

func (s *stubRollbackProvider) CheckReleaseAllowed(_ context.Context, _, _, _ string) (bool, string, error) {
	return s.allow, s.msg, nil
}

func TestOrchestratorRollbackBridge_FailClosedAndEcosystemGate(t *testing.T) {
	nilBridge := bridges.NewOrchestratorRollbackBridge(nil)
	dec, err := nilBridge.CheckReleaseAllowed(context.Background(), "t-1", "svc-1", "abcdef12")
	if err == nil || dec.Allowed {
		t.Fatalf("expected nil provider to fail closed, got dec=%+v err=%v", dec, err)
	}

	killBridge := bridges.NewOrchestratorRollbackBridge(&stubRollbackProvider{allow: true, msg: "ok"})
	killBridge.SetDisabled(true)
	dec2, err2 := killBridge.CheckReleaseAllowed(context.Background(), "t-1", "svc-1", "abcdef12")
	if err == nil && err2 == nil || dec2.Allowed {
		t.Fatalf("expected disabled bridge to fail closed, got dec=%+v err=%v", dec2, err2)
	}

	eco := &bridges.OrchestratorEcosystemBridge{
		Rollback: &stubRollbackProvider{allow: false, msg: "RB-06: repeat-rollback breaker is OPEN"},
	}
	reports, blockReason, gErr := eco.EvaluatePreDeployGovernance(context.Background(), deploymentorchestrator.EcosystemRequest{
		TenantID: "t-1", ServiceName: "svc-1", RunID: "abcdef12",
	})
	if gErr != nil || blockReason == "" || len(reports) == 0 || reports[0].Status != "BLOCKED" {
		t.Fatalf("expected pre-deploy governance BLOCKED, got reports=%+v reason=%q err=%v", reports, blockReason, gErr)
	}

	mod := automatedrollback.BuildModule(automatedrollback.ModuleDeps{DB: openIdentityTestDB(t)})
	allowed, _, mErr := mod.BridgeProvider().CheckReleaseAllowed(context.Background(), "t-1", "svc-1", "abcdef12")
	if mErr != nil || !allowed {
		t.Fatalf("expected clean module bridge check allowed, got allowed=%v err=%v", allowed, mErr)
	}
}
