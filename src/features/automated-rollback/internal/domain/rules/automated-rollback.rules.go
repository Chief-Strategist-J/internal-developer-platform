/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK PURE DECISION RULES (V.3 role 07, DM-01, DM-05, DM-06)

1. Purpose:
   - Implements pure Tier 1 signal supervision (RB-03, RB-07), Tier 2 pre-flight safety (RB-02, RB-05, RB-06, RB-08, RB-09),
     Tier 5 post-promotion data compatibility (RB-02), and Tier 6 repeat-rollback breaker calculation (RB-06).
2. Invariants:
   - Pure deterministic functions only; time and thresholds arrive via arguments (DM-01).
   - Missing or erroring signals never evaluate to SUCCESSFUL (RB-03).
   - Zero inline comments below this header.
*/

package rules

import (
	"fmt"
	"slices"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

func EvaluatePreflight(in contracts.PreflightInput, freeze *contracts.ServiceFreeze, policy contracts.RollbackPolicyConfig) contracts.PreflightDecision {
	reasons := make([]string, 0, 5)
	canaryEligible := true
	if in.HasContractMigration {
		canaryEligible = false
		reasons = append(reasons, "RB-02: contract migration detected; fix-forward manual release required")
	}
	if in.RemovesStableConfigKeys {
		reasons = append(reasons, "RB-02: removes config/secret read by stable version")
	}
	if !in.AllCanaryStepsHaveAnalysis {
		reasons = append(reasons, "RB-08: every canary step requires analysis")
	}
	if !in.StableHealthy {
		reasons = append(reasons, "RB-09: healthy stable ReplicaSet required before canary")
	}
	reasons = append(reasons, checkFreezeAndBreaker(in.TargetSHA, freeze)...)
	allowed := len(reasons) == 0 && canaryEligible
	path := "CANARY_ELIGIBLE"
	if !canaryEligible {
		path = "MANUAL_FIX_FORWARD"
	} else if !allowed {
		path = "BLOCKED"
	}
	return contracts.PreflightDecision{CanaryEligible: canaryEligible, Allowed: allowed, Path: path, Reasons: reasons}
}

func EvaluateFreezeGate(targetSHA string, freeze *contracts.ServiceFreeze) contracts.PreflightDecision {
	reasons := checkFreezeAndBreaker(targetSHA, freeze)
	allowed := len(reasons) == 0
	path := "FREEZE_GATE_CLEAR"
	if !allowed {
		path = "BLOCKED"
	}
	return contracts.PreflightDecision{CanaryEligible: allowed, Allowed: allowed, Path: path, Reasons: reasons}
}

func checkFreezeAndBreaker(targetSHA string, freeze *contracts.ServiceFreeze) []string {
	if freeze == nil {
		return nil
	}
	var out []string
	if freeze.BreakerState == contracts.BreakerOpen {
		out = append(out, "RB-06: repeat-rollback breaker is OPEN")
	}
	if slices.Contains(freeze.RolledBackSHAs, targetSHA) {
		out = append(out, fmt.Sprintf("RB-05: SHA %s was previously rolled back", targetSHA))
	} else if freeze.FrozenUntilNewSHA && freeze.LastRolledBackSHA == targetSHA {
		out = append(out, "RB-05: service frozen on rolled-back SHA")
	}
	return out
}

func EvaluateSignals(in contracts.SignalInput, policy contracts.RollbackPolicyConfig) contracts.SignalDecision {
	errDiff := in.CanaryErrorRatio - in.StableErrorRatio
	latRatio := computeLatencyRatio(in.CanaryP99Ms, in.StableP99Ms)
	if in.SignalErrored {
		return buildErrorSignalDecision(in, policy, errDiff, latRatio)
	}
	if in.PodUnhealthy {
		return contracts.SignalDecision{Verdict: contracts.VerdictFailed, ShouldAbort: true, Reason: "S1: unhealthy canary pod detected", RuleID: "RB-01", ErrorRatioDiff: errDiff, LatencyRatio: latRatio}
	}
	if in.SampleSize < policy.MinSample && !in.SyntheticProbesConfigured {
		return contracts.SignalDecision{Verdict: contracts.VerdictInconclusive, PauseForHuman: true, Reason: "RB-03: insufficient sample size without synthetic probes", RuleID: "RB-03", ErrorRatioDiff: errDiff, LatencyRatio: latRatio}
	}
	if errDiff > policy.ErrDelta {
		return contracts.SignalDecision{Verdict: contracts.VerdictFailed, ShouldAbort: true, Reason: fmt.Sprintf("S2: canary error delta %.4f exceeds %.4f", errDiff, policy.ErrDelta), RuleID: "RB-07", ErrorRatioDiff: errDiff, LatencyRatio: latRatio}
	}
	if policy.LatRatio > 0 && latRatio > policy.LatRatio {
		return contracts.SignalDecision{Verdict: contracts.VerdictFailed, ShouldAbort: true, Reason: fmt.Sprintf("S3: canary p99 latency ratio %.2f exceeds %.2f", latRatio, policy.LatRatio), RuleID: "RB-07", ErrorRatioDiff: errDiff, LatencyRatio: latRatio}
	}
	return contracts.SignalDecision{Verdict: contracts.VerdictSuccessful, Reason: "all canary-vs-stable signals within tolerance", RuleID: "RB-07", ErrorRatioDiff: errDiff, LatencyRatio: latRatio}
}

func buildErrorSignalDecision(in contracts.SignalInput, policy contracts.RollbackPolicyConfig, errDiff, latRatio float64) contracts.SignalDecision {
	shouldAbort := in.ConsecutiveErrors > policy.ConsecutiveErrMax
	return contracts.SignalDecision{
		Verdict:        contracts.VerdictError,
		ShouldAbort:    shouldAbort,
		PauseForHuman:  !shouldAbort,
		Reason:         "RB-03: analysis signal errored; missing/error signal never passes",
		RuleID:         "RB-03",
		ErrorRatioDiff: errDiff,
		LatencyRatio:   latRatio,
	}
}

func computeLatencyRatio(canaryP99Ms, stableP99Ms float64) float64 {
	if stableP99Ms <= 0 {
		return 1.0
	}
	return canaryP99Ms / stableP99Ms
}

func CanRollbackPostPromotion(in contracts.TriggerRollbackInput, policy contracts.RollbackPolicyConfig) (bool, bool, string) {
	if in.Mode == contracts.RollbackModeCanaryAbort {
		return true, false, ""
	}
	if !in.NewWritesReadableByOldVersion {
		return false, false, "RB-02: post-promotion rollback blocked because new writes are unreadable by old version; fix-forward required"
	}
	fastTrack := policy.RollbackWindow > 0 && in.RevisionsBehind > 0 && in.RevisionsBehind <= policy.RollbackWindow
	return true, fastTrack, ""
}

func ApplyRollbackToFreeze(existing *contracts.ServiceFreeze, ids [2]string, input contracts.TriggerRollbackInput, now time.Time, policy contracts.RollbackPolicyConfig) contracts.ServiceFreeze {
	if existing == nil {
		return newFreezeRecord(ids, input, now, policy)
	}
	next := *existing
	if !slices.Contains(next.RolledBackSHAs, input.AbortedSHA) {
		next.RolledBackSHAs = append(next.RolledBackSHAs, input.AbortedSHA)
	}
	next.FrozenUntilNewSHA = true
	next.LastRolledBackSHA = input.AbortedSHA
	if now.Sub(next.WindowStartedAt) > policy.BreakerWindow {
		next.WindowStartedAt = now
		next.RollbackCountInWindow = 1
	} else {
		next.RollbackCountInWindow++
	}
	if policy.MaxPerWindow > 0 && next.RollbackCountInWindow > policy.MaxPerWindow {
		next.BreakerState = contracts.BreakerOpen
	}
	next.UpdatedAt = now
	return next
}

func newFreezeRecord(ids [2]string, input contracts.TriggerRollbackInput, now time.Time, policy contracts.RollbackPolicyConfig) contracts.ServiceFreeze {
	breaker := contracts.BreakerClosed
	if policy.MaxPerWindow > 0 && 1 > policy.MaxPerWindow {
		breaker = contracts.BreakerOpen
	}
	return contracts.ServiceFreeze{
		ID: ids[0], TenantID: input.TenantID, ServiceName: input.ServiceName,
		FrozenUntilNewSHA: true, LastRolledBackSHA: input.AbortedSHA,
		RolledBackSHAs: []string{input.AbortedSHA}, RollbackCountInWindow: 1,
		WindowStartedAt: now, BreakerState: breaker, CorrelationID: ids[1],
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}
