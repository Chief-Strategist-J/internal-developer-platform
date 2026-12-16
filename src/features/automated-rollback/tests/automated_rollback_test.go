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
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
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
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: failingDrainSignals{}, Policy: testPolicy(), Wait: noWait, Spawn: runInline,
	})
	blocked, err := svcBlocked.TriggerRollback(ctx, contracts.TriggerRollbackInput{
		TenantID: "t-1", ServiceName: "payments-api", RolloutID: "r-1",
		AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222", Mode: contracts.RollbackModeCanaryAbort, Reason: "error spike",
	})
	if err != nil {
		t.Fatalf("request must be accepted before the abort pipeline runs: %v", err)
	}
	failed, gErr := svcBlocked.GetRollback(ctx, "t-1", blocked.PublicID)
	if gErr != nil || failed.Status != contracts.RollbackStatusFailed {
		t.Fatalf("expected RB-01 drain failure to block scale-down and record FAILED, got %+v err=%v", failed, gErr)
	}
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: testPolicy(), Wait: noWait, Spawn: runInline,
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
		current, cErr := svc.GetRollback(ctx, "t-1", ev.PublicID)
		if cErr != nil || current.Status != contracts.RollbackStatusRevertPROpened {
			t.Fatalf("pipeline %d should have opened the revert PR: %+v err=%v", idx, current, cErr)
		}
		rec, rErr := svc.ReconcileGit(ctx, contracts.ReconcileGitInput{
			TenantID: "t-1", PublicID: ev.PublicID, RevertPRURL: current.RevertPRURL,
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
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Wait: noWait})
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

func TestDrainWaitUsesConfiguredWindowBeforeVerifying(t *testing.T) {
	var waited time.Duration
	deps := service.ServiceDeps{
		Repo: adapters.NewMemoryRepositoryAdapter(), Rollout: adapters.NewFakeControlPlaneAdapter(), GitOps: adapters.NewFakeControlPlaneAdapter(),
		GitRevert: adapters.NewFakeControlPlaneAdapter(), Signals: adapters.NewFakeControlPlaneAdapter(), Policy: testPolicy(),
		Wait: func(_ context.Context, d time.Duration) error {
			waited = d
			return nil
		},
		Spawn: runInline,
	}
	svc := service.NewAutomatedRollbackService(deps)
	_, err := svc.TriggerRollback(context.Background(), contracts.TriggerRollbackInput{
		TenantID: "t-1", ServiceName: "svc", RolloutID: "r1", AbortedSHA: "abc1234", TargetSHA: "def5678", Mode: contracts.RollbackModeCanaryAbort, Reason: "regression",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if waited != testPolicy().DrainDuration {
		t.Fatalf("drain wait = %v, want %v", waited, testPolicy().DrainDuration)
	}
}

func TestInconclusiveTimeoutFailsClosedUntilItsOwnValueIsConfigured(t *testing.T) {
	pol := testPolicy()
	pol.InconclusiveMax = 0
	if err := pol.Validate(); err != nil {
		t.Fatalf("policy without inconclusive_max must still be valid for the other rules: %v", err)
	}
	deps := service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Policy: pol, Wait: noWait}
	_, err := service.NewAutomatedRollbackService(deps).EvaluateInconclusivePause(context.Background(), time.Now())
	if err == nil || !strings.Contains(err.Error(), "inconclusive_max") {
		t.Fatalf("expected a fail-closed error naming inconclusive_max, got %v", err)
	}
}

func TestTriggerRollbackReturnsBeforeAbortPipelineRuns(t *testing.T) {
	ctx := context.Background()
	repo := adapters.NewMemoryRepositoryAdapter()
	fk := adapters.NewFakeControlPlaneAdapter()
	var pending func()
	var waited time.Duration
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: testPolicy(),
		Wait:  func(_ context.Context, d time.Duration) error { waited = d; return nil },
		Spawn: func(ctx context.Context, run func(context.Context)) { pending = func() { run(ctx) } },
	})
	ev, err := svc.TriggerRollback(ctx, contracts.TriggerRollbackInput{
		TenantID: "t-1", ServiceName: "svc", RolloutID: "r-1", AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222",
		Mode: contracts.RollbackModeCanaryAbort, Reason: "regression",
	})
	if err != nil || ev.Status != contracts.RollbackStatusAborting || waited != 0 || pending == nil {
		t.Fatalf("expected an ABORTING event before any drain wait: ev=%+v waited=%v pending=%v err=%v", ev, waited, pending != nil, err)
	}
	freeze, fErr := repo.GetServiceFreeze(ctx, "t-1", "svc")
	if fErr != nil || freeze == nil || !freeze.FrozenUntilNewSHA {
		t.Fatalf("service must be frozen as soon as the abort is accepted: %+v err=%v", freeze, fErr)
	}
	pending()
	done, gErr := svc.GetRollback(ctx, "t-1", ev.PublicID)
	if gErr != nil || done.Status != contracts.RollbackStatusRevertPROpened || waited != testPolicy().DrainDuration {
		t.Fatalf("expected REVERT_PR_OPENED after the pipeline ran with the configured drain: %+v waited=%v err=%v", done, waited, gErr)
	}
}
