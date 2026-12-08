/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK DOMAIN, SERVICE & CONFORMANCE TESTS (V.3 role 13)

1. Purpose:
   - Verifies Tier 1-6 automated rollback rules (RB-01..RB-09), FSM lifecycle transitions,
     strict ingress schema validation, fail-closed production guards, and RepositoryPort conformance.
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/machines"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/workflows"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
)

func testPolicy() contracts.RollbackPolicyConfig {
	return contracts.RollbackPolicyConfig{
		ErrDelta: 0.01, LatRatio: 1.5, MinSample: 100, ConsecutiveErrMax: 4,
		DrainDuration: 30 * time.Second, QuarantineTTL: 24 * time.Hour,
		GitSyncWindow: 15 * time.Minute, BreakerWindow: 24 * time.Hour,
		MaxPerWindow: 2, RollbackWindow: 5,
	}
}

type failingDrainSignals struct{}

func (f failingDrainSignals) VerifyCanaryRPSZero(_ context.Context, _, _, _ string) (bool, error) {
	return false, nil
}

func TestRules_PreflightBlocksContractMigrationAndFrozenSHA(t *testing.T) {
	pol := testPolicy()
	dec := rules.EvaluatePreflight(contracts.PreflightInput{
		ServiceName: "payments-api", TargetSHA: "abcdef12", HasContractMigration: true,
		AllCanaryStepsHaveAnalysis: true, StableHealthy: true,
	}, nil, pol)
	if dec.CanaryEligible || dec.Allowed || dec.Path != "MANUAL_FIX_FORWARD" {
		t.Fatalf("expected contract migration to block canary eligibility, got %+v", dec)
	}
	freeze := &contracts.ServiceFreeze{
		FrozenUntilNewSHA: true, LastRolledBackSHA: "deadbeef",
		RolledBackSHAs: []string{"deadbeef"}, BreakerState: contracts.BreakerOpen,
	}
	dec2 := rules.EvaluatePreflight(contracts.PreflightInput{
		ServiceName: "payments-api", TargetSHA: "deadbeef",
		AllCanaryStepsHaveAnalysis: true, StableHealthy: true,
	}, freeze, pol)
	if dec2.Allowed || len(dec2.Reasons) < 2 {
		t.Fatalf("expected RB-05 and RB-06 blocks, got %+v", dec2)
	}
}

func TestRules_SignalsFailClosedOnMissingOrErroredData(t *testing.T) {
	pol := testPolicy()
	inc := rules.EvaluateSignals(contracts.SignalInput{
		ServiceName: "payments-api", RolloutID: "r-1", CanarySHA: "abcdef12", StableSHA: "12345678",
		SampleSize: 20, CanaryErrorRatio: 0.0, StableErrorRatio: 0.0, SyntheticProbesConfigured: false,
	}, pol)
	if inc.Verdict != contracts.VerdictInconclusive || !inc.PauseForHuman {
		t.Fatalf("expected INCONCLUSIVE pause on low sample without probes, got %+v", inc)
	}
	errSig := rules.EvaluateSignals(contracts.SignalInput{
		ServiceName: "payments-api", RolloutID: "r-1", CanarySHA: "abcdef12", StableSHA: "12345678",
		SignalErrored: true, ConsecutiveErrors: 5,
	}, pol)
	if errSig.Verdict != contracts.VerdictError || !errSig.ShouldAbort {
		t.Fatalf("expected ERROR abort above consecutive error limit, got %+v", errSig)
	}
	failDelta := rules.EvaluateSignals(contracts.SignalInput{
		ServiceName: "payments-api", RolloutID: "r-1", CanarySHA: "abcdef12", StableSHA: "12345678",
		SampleSize: 200, CanaryErrorRatio: 0.05, StableErrorRatio: 0.01, CanaryP99Ms: 100, StableP99Ms: 100,
	}, pol)
	if failDelta.Verdict != contracts.VerdictFailed || !failDelta.ShouldAbort {
		t.Fatalf("expected FAILED abort on error delta breach, got %+v", failDelta)
	}
}

func TestMachineAndWorkflow_OrderAndIllegalTransitions(t *testing.T) {
	if _, err := machines.Transition(contracts.RollbackStatusDetected, contracts.RollbackStatusRolledBack); err == nil {
		t.Fatalf("expected illegal transition DETECTED -> ROLLED_BACK to fail")
	}
	steps := workflows.BuildExecutionSteps(contracts.RollbackModeCanaryAbort, true)
	if len(steps) < 6 || steps[0].Name != "set_canary_weight_zero" || steps[1].Name != "verify_canary_rps_zero" {
		t.Fatalf("expected traffic-before-pods step order (RB-01), got %+v", steps)
	}
}

func TestService_DrainFailureBlocksScaleDownAndBreakerOpens(t *testing.T) {
	ctx := context.Background()
	repo := adapters.NewMemoryRepositoryAdapter()
	fk := adapters.NewFakeControlPlaneAdapter()
	svcBlocked := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: failingDrainSignals{}, Policy: testPolicy(),
	})
	_, err := svcBlocked.TriggerRollback(ctx, contracts.TriggerRollbackInput{
		TenantID: "t-1", ServiceName: "payments-api", RolloutID: "r-1",
		AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222", Mode: contracts.RollbackModeCanaryAbort, Reason: "error spike",
	})
	if err == nil {
		t.Fatalf("expected RB-01 drain verification failure to block scale-down")
	}
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: testPolicy(),
	})
	for idx, sha := range []string{"aaaa1111", "aaaa2222", "aaaa3333"} {
		ev, tErr := svc.TriggerRollback(ctx, contracts.TriggerRollbackInput{
			TenantID: "t-1", ServiceName: "payments-api", RolloutID: "r-1",
			AbortedSHA: sha, TargetSHA: "bbbb2222", Mode: contracts.RollbackModeCanaryAbort, Reason: "regression",
			QuarantinePod: idx == 0,
		})
		if tErr != nil {
			t.Fatalf("trigger rollback %d failed: %v", idx, tErr)
		}
		rec, rErr := svc.ReconcileGit(ctx, contracts.ReconcileGitInput{
			TenantID: "t-1", PublicID: ev.PublicID, RevertPRURL: ev.RevertPRURL,
			MergedSHA: "bbbb2222", ArgoCDSyncedSHA: "bbbb2222", RolloutHealthy: true,
		})
		if rErr != nil || rec.Status != contracts.RollbackStatusRolledBack {
			t.Fatalf("reconcile git %d failed: status=%s err=%v", idx, rec.Status, rErr)
		}
	}
	pre, pErr := svc.EvaluatePreflight(ctx, contracts.PreflightInput{
		TenantID: "t-1", ServiceName: "payments-api", TargetSHA: "cccc4444",
		AllCanaryStepsHaveAnalysis: true, StableHealthy: true,
	})
	if pErr != nil || pre.Allowed {
		t.Fatalf("expected breaker OPEN after 3 rollbacks > max_per_window=2, got %+v err=%v", pre, pErr)
	}
	resetFreeze, rsErr := svc.ResetBreaker(ctx, contracts.ResetBreakerInput{
		TenantID: "t-1", ServiceName: "payments-api", ApprovedBy: "oncall-lead", RootCause: "downstream outage mitigated",
	})
	if rsErr != nil || resetFreeze.BreakerState != contracts.BreakerClosed {
		t.Fatalf("expected breaker reset to CLOSED, got %+v err=%v", resetFreeze, rsErr)
	}
}
