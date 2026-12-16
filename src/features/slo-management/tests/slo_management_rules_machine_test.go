/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT DOMAIN RULES & STATE MACHINE TESTS (DM-90..DM-97)

 1. Role:
    - Hermetically tests SLOPolicyConfig validation (I-19a), fixed-point integer SLI/error budget math,
      Case 01 low-volume skew suppression, P0-01 multi-window multi-burn-rate alerting, P1-02 freeze gate
      with exemptions and VP/Director override authority/expiry, Tier 4 monthly scorecards, and 3 FSMs.
 2. Invariants:
    - Zero I/O, deterministic time.Time, zero inline comments below package, <= 30 lines, <= 5 params.
*/
package tests

import (
	"testing"
	"time"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/machines"
	"internal-developer-platform/src/features/slo-management/internal/domain/rules"
	"internal-developer-platform/src/features/slo-management/internal/domain/workflows"
)

func TestRules_PolicyConfigFailsClosedWhenUnset(t *testing.T) {
	cfg := testPolicyConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid policy config failed: %v", err)
	}
	nilThresh := cfg
	nilThresh.FreezeThresholdPpm = nil
	if err := nilThresh.Validate(); err == nil {
		t.Fatal("expected nil FreezeThresholdPpm to fail closed")
	}
	badHyst := cfg
	badHyst.AutoRecoveryHysteresisPpm = int64Ptr(-1)
	if err := badHyst.Validate(); err == nil {
		t.Fatal("expected AutoRecoveryHysteresisPpm < FreezeThresholdPpm to fail closed")
	}
	badBurn := cfg
	badBurn.Critical.ShortWindowSeconds = badBurn.Critical.LongWindowSeconds
	if err := badBurn.Validate(); err == nil {
		t.Fatal("expected invalid burn window rule to fail closed")
	}
	badMode := cfg
	badMode.DefaultFreezeMode = "BYPASS"
	if err := badMode.Validate(); err == nil {
		t.Fatal("expected invalid DefaultFreezeMode to fail closed")
	}
}

func TestRules_SLIAndErrorBudgetMathAndCase01LowVolume(t *testing.T) {
	cfg := testPolicyConfig()
	slo := compliantSLODefinition()
	calc, err := rules.CalculateErrorBudget(slo, contracts.SLIMetricSample{TotalRequests: 100000, ConsumedErrors: 50}, cfg)
	if err != nil || calc.AllowableErrors != 100 || calc.SLIPpm != 999500 || calc.RemainingBudgetPpm != 500000 || calc.BudgetState != contracts.BudgetStateCalculated {
		t.Fatalf("unexpected 50%% budget calc: %+v err=%v", calc, err)
	}
	depleted, err := rules.CalculateErrorBudget(slo, contracts.SLIMetricSample{TotalRequests: 10000, ConsumedErrors: 10}, cfg)
	if err != nil || depleted.RemainingBudgetPpm != 0 || depleted.BudgetState != contracts.BudgetStateErrorBudgetDepleted {
		t.Fatalf("expected ERROR_BUDGET_DEPLETED at 0%% remaining: %+v err=%v", depleted, err)
	}
	weekend, err := rules.CalculateErrorBudget(slo, contracts.SLIMetricSample{TotalRequests: 2, ConsumedErrors: 2}, cfg)
	if err != nil || !weekend.LowVolumeDeferred || weekend.BudgetState != contracts.BudgetStateDeferredLowTraffic {
		t.Fatalf("Case 01: expected DEFERRED_LOW_TRAFFIC for 2/2 weekend errors, got %+v err=%v", weekend, err)
	}
	floorBreach, err := rules.CalculateErrorBudget(slo, contracts.SLIMetricSample{TotalRequests: 10, ConsumedErrors: 5}, cfg)
	if err != nil || floorBreach.LowVolumeDeferred || floorBreach.BudgetState != contracts.BudgetStateErrorBudgetDepleted {
		t.Fatalf("Case 01: expected depletion when consumed >= MinAbsoluteErrorCount, got %+v err=%v", floorBreach, err)
	}
}

func TestRules_MultiWindowMultiBurnRateAndSuppression(t *testing.T) {
	cfg := testPolicyConfig()
	crit, err := rules.EvaluateBurnRate(contracts.SLIMetricSample{Long1hBurnMilli: 14400, Short5mBurnMilli: 15000}, false, cfg)
	if err != nil || !crit.ShouldDispatch || crit.Classification != contracts.BurnClassCritical || crit.Channel != contracts.AlertChannelPagerDuty || crit.SLAMinutes != 5 {
		t.Fatalf("expected 14.4x critical PagerDuty dispatch, got %+v err=%v", crit, err)
	}
	suppressed, err := rules.EvaluateBurnRate(contracts.SLIMetricSample{Long1hBurnMilli: 18000, Short5mBurnMilli: 1200}, false, cfg)
	if err != nil || suppressed.ShouldDispatch || suppressed.Classification != contracts.BurnClassOK {
		t.Fatalf("P0-01: expected spike-ceased short window to suppress alert, got %+v err=%v", suppressed, err)
	}
	sev, err := rules.EvaluateBurnRate(contracts.SLIMetricSample{Long6hBurnMilli: 6000, Short30mBurnMilli: 6500}, false, cfg)
	if err != nil || !sev.ShouldDispatch || sev.Classification != contracts.BurnClassSevere || sev.SLAMinutes != 15 {
		t.Fatalf("expected 6x severe PagerDuty dispatch, got %+v err=%v", sev, err)
	}
	slow, err := rules.EvaluateBurnRate(contracts.SLIMetricSample{SlowLongBurnMilli: 1100, SlowShortBurnMilli: 1200}, false, cfg)
	if err != nil || !slow.ShouldDispatch || slow.Classification != contracts.BurnClassSlow || slow.Channel != contracts.AlertChannelJira {
		t.Fatalf("expected 1x slow burn Jira dispatch, got %+v err=%v", slow, err)
	}
	lowVol, err := rules.EvaluateBurnRate(contracts.SLIMetricSample{Long1hBurnMilli: 50000, Short5mBurnMilli: 50000}, true, cfg)
	if err != nil || lowVol.ShouldDispatch || lowVol.Classification != contracts.BurnClassSuppressedLowTraffic {
		t.Fatalf("Case 01: expected low volume to suppress burn dispatch, got %+v err=%v", lowVol, err)
	}
}

func TestRules_FreezeGateExemptionsAndOverrideAuthorityExpiry(t *testing.T) {
	cfg := testPolicyConfig()
	slo := compliantSLODefinition()
	slo.ID, slo.Status = "slo-1", contracts.SLOStatusFrozen
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	if _, err := rules.ValidateCreateOverride(slo, contracts.CreateOverrideCommand{
		TenantID: "tenant-alpha", SLOID: "slo-1", ApprovedBy: "dev-bob", CallerRoles: []string{"DEVELOPER"}, Justification: "ship", TTLSeconds: 3600,
	}, true, cfg); err == nil {
		t.Fatal("expected non-VP/Director role to be rejected")
	}
	if _, err := rules.ValidateCreateOverride(slo, contracts.CreateOverrideCommand{
		TenantID: "tenant-alpha", SLOID: "slo-1", ApprovedBy: "vp-alice", CallerRoles: []string{"VP_ENGINEERING"}, Justification: "urgent", TTLSeconds: cfg.OverrideMaxTTLSeconds + 1,
	}, true, cfg); err == nil {
		t.Fatal("expected TTL exceeding OverrideMaxTTLSeconds to be rejected")
	}
	assertFrozenGateDecisions(t, slo, now)
}

func assertFrozenGateDecisions(t *testing.T, slo contracts.SLODefinition, now time.Time) {
	t.Helper()
	ov := &contracts.BudgetOverride{
		ID: "ov-1", Status: contracts.OverrideStatusActive, ExpiresAt: now.Add(30 * time.Minute),
		OverrideTokenHash: rules.HashOverrideToken("secret-vp-token"),
	}
	blocked := rules.EvaluateBudgetGate(rules.BudgetGateInput{
		SLO: slo, RemainingBudgetPpm: 0, FreezeActive: true, Now: now,
		Cmd: contracts.BudgetGateCheckCommand{DeploymentType: contracts.DeploymentTypeFeature, Enforce: true},
	})
	if blocked.Allowed || blocked.ReasonCode != "ERROR_BUDGET_EXHAUSTED" {
		t.Fatalf("expected feature deploy blocked during freeze, got %+v", blocked)
	}
	hotfix := rules.EvaluateBudgetGate(rules.BudgetGateInput{
		SLO: slo, RemainingBudgetPpm: 0, FreezeActive: true, Now: now,
		Cmd: contracts.BudgetGateCheckCommand{DeploymentType: contracts.DeploymentTypeHotfix, Enforce: true},
	})
	if !hotfix.Allowed || hotfix.ReasonCode != "EXEMPT_DEPLOYMENT_TYPE" {
		t.Fatalf("expected hotfix exemption during freeze, got %+v", hotfix)
	}
	expiredDec := rules.EvaluateBudgetGate(rules.BudgetGateInput{
		SLO: slo, RemainingBudgetPpm: 0, FreezeActive: true, Override: ov, Now: now.Add(time.Hour),
		Cmd: contracts.BudgetGateCheckCommand{DeploymentType: contracts.DeploymentTypeFeature, OverrideToken: "secret-vp-token", Enforce: true},
	})
	if expiredDec.Allowed {
		t.Fatal("expected expired override token to be rejected")
	}
}

func TestRules_MonthlyScorecardAndEvaluationHysteresis(t *testing.T) {
	slo := compliantSLODefinition()
	slo.ID = "slo-1"
	green := rules.ClassifyScorecardEntry(slo, 999000, 0)
	red := rules.ClassifyScorecardEntry(slo, 998500, -500000)
	if green.Rating != contracts.ScorecardRatingGreen || green.ReliabilitySprintRequired {
		t.Fatalf("expected GREEN at exact target, got %+v", green)
	}
	if red.Rating != contracts.ScorecardRatingRed || !red.ReliabilitySprintRequired {
		t.Fatalf("expected RED with reliability sprint when SLI < SLO, got %+v", red)
	}
	plan, err := workflows.BuildMonthlyScorecardPlan(workflows.ScorecardPlanInput{
		TenantID: "tenant-alpha", PeriodMonth: "2026-12", Now: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		Items: []workflows.ServiceScorecardInput{
			{SLO: slo, AchievedSLIPpm: 999500, RemainingBudgetPpm: 500000},
			{SLO: slo, AchievedSLIPpm: 998000, RemainingBudgetPpm: -100000},
		},
	})
	if err != nil || plan.ServiceCount != 2 || plan.MetCount != 1 || plan.BreachedCount != 1 {
		t.Fatalf("unexpected monthly scorecard plan: %+v err=%v", plan, err)
	}
}

func TestMachines_SLOOverrideAndAlertDispatchFSMs(t *testing.T) {
	s, err := machines.TransitionSLOStatus(contracts.SLOStatusDraft, machines.EventActivateSLO)
	if err != nil || s != contracts.SLOStatusActive {
		t.Fatalf("expected ACTIVE, got %s err=%v", s, err)
	}
	s, err = machines.TransitionSLOStatus(s, machines.EventFreezeSLO)
	if err != nil || s != contracts.SLOStatusFrozen {
		t.Fatalf("expected FROZEN, got %s err=%v", s, err)
	}
	if _, err := machines.TransitionSLOStatus(contracts.SLOStatusRetired, machines.EventActivateSLO); err == nil {
		t.Fatal("expected terminal RETIRED SLO to reject transitions")
	}
	ov, err := machines.TransitionOverrideStatus(contracts.OverrideStatusActive, machines.EventConsumeOverride)
	if err != nil || ov != contracts.OverrideStatusConsumed {
		t.Fatalf("expected CONSUMED override, got %s err=%v", ov, err)
	}
	if _, err := machines.TransitionOverrideStatus(ov, machines.EventConsumeOverride); err == nil {
		t.Fatal("expected consumed override to reject second consume")
	}
	disp, err := machines.TransitionAlertDispatch(contracts.DispatchStatusPending, machines.EventDispatchAmbiguous)
	if err != nil || disp != contracts.DispatchStatusPendingConfirmation {
		t.Fatalf("expected PENDING_CONFIRMATION, got %s err=%v", disp, err)
	}
}
