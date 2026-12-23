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
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/machines"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/workflows"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
)

func runInline(ctx context.Context, run func(context.Context)) {
	run(ctx)
}

func noWait(context.Context, time.Duration) error {
	return nil
}

func testPolicy() contracts.RollbackPolicyConfig {
	return contracts.RollbackPolicyConfig{
		ErrDelta: 0.01, LatRatio: 1.5, MinSample: 100, ConsecutiveErrMax: 4,
		DrainDuration: 30 * time.Second, QuarantineTTL: 24 * time.Hour,
		GitSyncWindow: 15 * time.Minute, BreakerWindow: 24 * time.Hour,
		MaxPerWindow: 2, RollbackWindow: 5, InconclusiveMax: 10 * time.Minute,
		ScaleDownDelay: 30 * time.Second,
	}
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

func TestPolicyValidateNamesEveryMissingParameter(t *testing.T) {
	err := contracts.RollbackPolicyConfig{}.Validate()
	if err == nil {
		t.Fatal("expected an empty policy to be rejected")
	}
	for _, name := range []string{"err_delta", "lat_ratio", "min_sample", "consecutive_err_max", "drain", "quarantine", "git_sync", "breaker_window", "max_per_window"} {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("expected %q in %q", name, err.Error())
		}
	}
	if validErr := testPolicy().Validate(); validErr != nil {
		t.Fatalf("test policy must be valid: %v", validErr)
	}
}

func TestServiceFailsClosedWithoutPolicy(t *testing.T) {
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: newRepo(t), Wait: noWait})
	_, err := svc.EvaluateSignals(context.Background(), contracts.SignalInput{ServiceName: "svc", RolloutID: "r1", CanarySHA: "abc1234", StableSHA: "def5678"})
	if err == nil {
		t.Fatal("expected EvaluateSignals to refuse to run without a configured policy")
	}
	_, err = svc.TriggerRollback(context.Background(), contracts.TriggerRollbackInput{ServiceName: "svc"})
	if err == nil {
		t.Fatal("expected TriggerRollback to refuse to run without a configured policy")
	}
}

func TestInconclusivePauseAbortsOnlyAfterConfiguredWindow(t *testing.T) {
	pol := testPolicy()
	pausedAt := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	early := rules.EvaluateInconclusiveTimeout(pausedAt, pausedAt.Add(pol.InconclusiveMax-time.Second), pol)
	if early.ShouldAbort || !early.PauseForHuman {
		t.Fatalf("expected pause before the window elapses, got %+v", early)
	}
	late := rules.EvaluateInconclusiveTimeout(pausedAt, pausedAt.Add(pol.InconclusiveMax), pol)
	if !late.ShouldAbort || late.PauseForHuman || late.RuleID != contracts.RuleIDEC04 {
		t.Fatalf("expected abort at the window, got %+v", late)
	}
}

func TestInconclusiveTimeoutFailsClosedUntilItsOwnValueIsConfigured(t *testing.T) {
	pol := testPolicy()
	pol.InconclusiveMax = 0
	if err := pol.Validate(); err != nil {
		t.Fatalf("policy without inconclusive_max must still be valid for the other rules: %v", err)
	}
	deps := service.ServiceDeps{Repo: newRepo(t), Policy: pol, Wait: noWait}
	_, err := service.NewAutomatedRollbackService(deps).EvaluateInconclusivePause(context.Background(), time.Now())
	if err == nil || !strings.Contains(err.Error(), "inconclusive_max") {
		t.Fatalf("expected a fail-closed error naming inconclusive_max, got %v", err)
	}
}
