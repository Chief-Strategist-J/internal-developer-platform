/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK PURE DECISION RULES (V.3 role 07, DM-01, DM-05, DM-06)

1. Purpose:
   - Implements pure Tier 1 signal supervision (RB-03, RB-07), Tier 2 pre-flight safety (RB-02, RB-05, RB-06, RB-08, RB-09),
     Tier 5 post-promotion data compatibility (RB-02), Tier 6 repeat-rollback breaker calculation (RB-06),
     and the inconclusive-pause timeout (EC-R04).
2. Invariants:
   - Pure deterministic functions only; time and thresholds arrive via arguments (DM-01).
   - Missing or erroring signals never evaluate to SUCCESSFUL (RB-03).
   - Rule identifiers, signal identifiers and paths are typed constants from contracts; every message is one row of
     reasonTable, the decision table for this role. No message literal appears in a decision function.
   - Zero inline comments below this header.
*/

package rules

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
)

type reasonCode int

const (
	reasonContractMigration reasonCode = iota
	reasonConfigRemoval
	reasonMissingAnalysis
	reasonStableUnhealthy
	reasonBreakerOpen
	reasonRolledBackSHA
	reasonFrozenOnSHA
	reasonPodUnhealthy
	reasonInsufficientSample
	reasonErrorDelta
	reasonLatencyRatio
	reasonSignalsWithinTolerance
	reasonSignalErrored
	reasonUnreadableWrites
	reasonInconclusiveTimeout
	reasonInconclusivePaused
	reasonSharedDependency
	reasonSaturation
	reasonSaturationMissing
	reasonGitSyncExceeded
	reasonSLOBurn
	reasonSLOMissing
	reasonSoakIncomplete
	reasonProbeFailed
	reasonFirstDeployUnapproved
	reasonFirstDeployTimeout
	reasonCorrelated
)

type reasonEntry struct {
	rule  contracts.RuleID
	label string
	text  string
}

var reasonTable = map[reasonCode]reasonEntry{
	reasonContractMigration:      {contracts.RuleIDRB02, string(contracts.RuleIDRB02), "contract migration detected; fix-forward manual release required"},
	reasonConfigRemoval:          {contracts.RuleIDRB02, string(contracts.RuleIDRB02), "removes config/secret read by stable version"},
	reasonMissingAnalysis:        {contracts.RuleIDRB08, string(contracts.RuleIDRB08), "every canary step requires analysis"},
	reasonStableUnhealthy:        {contracts.RuleIDRB09, string(contracts.RuleIDRB09), "healthy stable ReplicaSet required before canary"},
	reasonBreakerOpen:            {contracts.RuleIDRB06, string(contracts.RuleIDRB06), "repeat-rollback breaker is OPEN"},
	reasonRolledBackSHA:          {contracts.RuleIDRB05, string(contracts.RuleIDRB05), "SHA %s was previously rolled back"},
	reasonFrozenOnSHA:            {contracts.RuleIDRB05, string(contracts.RuleIDRB05), "service frozen on rolled-back SHA"},
	reasonPodUnhealthy:           {contracts.RuleIDRB01, string(contracts.SignalS1), "unhealthy canary pod detected"},
	reasonInsufficientSample:     {contracts.RuleIDRB03, string(contracts.RuleIDRB03), "insufficient sample size without synthetic probes"},
	reasonErrorDelta:             {contracts.RuleIDRB07, string(contracts.SignalS2), "canary error delta %.4f exceeds %.4f"},
	reasonLatencyRatio:           {contracts.RuleIDRB07, string(contracts.SignalS3), "canary p99 latency ratio %.2f exceeds %.2f"},
	reasonSignalsWithinTolerance: {contracts.RuleIDRB07, "", "all canary-vs-stable signals within tolerance"},
	reasonSignalErrored:          {contracts.RuleIDRB03, string(contracts.RuleIDRB03), "analysis signal errored; missing/error signal never passes"},
	reasonUnreadableWrites:       {contracts.RuleIDRB02, string(contracts.RuleIDRB02), "post-promotion rollback blocked because new writes are unreadable by old version; fix-forward required"},
	reasonInconclusiveTimeout:    {contracts.RuleIDEC04, string(contracts.RuleIDEC04), "no decision within inconclusive_max; partial traffic never left indefinitely"},
	reasonInconclusivePaused:     {contracts.RuleIDEC04, string(contracts.RuleIDEC04), "paused awaiting on-call decision"},
	reasonSharedDependency:       {contracts.RuleIDEC02, string(contracts.RuleIDEC02), "%d peer services sharing the dependency are also degraded; shared-cause outage, pausing instead of aborting"},
	reasonSaturation:             {contracts.RuleIDRB07, string(contracts.SignalS4), "canary saturation %.2f exceeds %.2f"},
	reasonSaturationMissing:      {contracts.RuleIDRB03, string(contracts.RuleIDRB03), "saturation signal missing or errored; missing/error signal never passes"},
	reasonGitSyncExceeded:        {contracts.RuleIDRB04, string(contracts.RuleIDRB04), "revert not synced within git sync window; paging on-call"},
	reasonSLOBurn:                {contracts.RuleIDEC11, string(contracts.SignalS5), "segment %s SLO burn short %.2f / long %.2f exceeds %.2f / %.2f"},
	reasonSLOMissing:             {contracts.RuleIDRB03, string(contracts.RuleIDRB03), "SLO segment %s missing or errored; missing/error signal never passes"},
	reasonSoakIncomplete:         {contracts.RuleIDEC12, string(contracts.RuleIDEC12), "soak window not elapsed; promotion held"},
	reasonProbeFailed:            {contracts.RuleIDRB03, string(contracts.RuleIDRB03), "synthetic probes below success threshold"},
	reasonFirstDeployUnapproved:  {contracts.RuleIDRB12, string(contracts.RuleIDRB12), "first deploy has no rollback target; manual approval by role %s required"},
	reasonFirstDeployTimeout:     {contracts.RuleIDRB12, string(contracts.RuleIDRB12), "first-deploy approval not granted within the approval timeout; blocked"},
	reasonCorrelated:             {contracts.RuleIDRB06, string(contracts.RuleIDRB06), "%d services rolled back within the correlation window; platform incident"},
}

func reasonText(code reasonCode, args ...any) string {
	entry := reasonTable[code]
	body := fmt.Sprintf(entry.text, args...)
	if entry.label == "" {
		return body
	}
	return entry.label + ": " + body
}

func reasonRule(code reasonCode) contracts.RuleID {
	return reasonTable[code].rule
}

func EvaluatePreflight(in contracts.PreflightInput, freeze *contracts.ServiceFreeze, policy contracts.RollbackPolicyConfig) contracts.PreflightDecision {
	reasons := make([]string, 0, 5)
	canaryEligible := true
	if in.HasContractMigration {
		canaryEligible = false
		reasons = append(reasons, reasonText(reasonContractMigration))
	}
	if in.RemovesStableConfigKeys {
		reasons = append(reasons, reasonText(reasonConfigRemoval))
	}
	if !in.AllCanaryStepsHaveAnalysis {
		reasons = append(reasons, reasonText(reasonMissingAnalysis))
	}
	if !in.StableHealthy {
		reasons = append(reasons, reasonText(reasonStableUnhealthy))
	}
	reasons = append(reasons, checkFreezeAndBreaker(in.TargetSHA, freeze)...)
	allowed := len(reasons) == 0 && canaryEligible
	path := contracts.PathCanaryEligible
	if !canaryEligible {
		path = contracts.PathManualFixForward
	} else if !allowed {
		path = contracts.PathBlocked
	}
	return contracts.PreflightDecision{CanaryEligible: canaryEligible, Allowed: allowed, Path: path, Reasons: reasons}
}

func EvaluateFreezeGate(targetSHA string, freeze *contracts.ServiceFreeze) contracts.PreflightDecision {
	reasons := checkFreezeAndBreaker(targetSHA, freeze)
	allowed := len(reasons) == 0
	path := contracts.PathFreezeGateClear
	if !allowed {
		path = contracts.PathBlocked
	}
	return contracts.PreflightDecision{CanaryEligible: allowed, Allowed: allowed, Path: path, Reasons: reasons}
}

func checkFreezeAndBreaker(targetSHA string, freeze *contracts.ServiceFreeze) []string {
	if freeze == nil {
		return nil
	}
	var out []string
	if freeze.BreakerState == contracts.BreakerOpen {
		out = append(out, reasonText(reasonBreakerOpen))
	}
	if slices.Contains(freeze.RolledBackSHAs, targetSHA) {
		out = append(out, reasonText(reasonRolledBackSHA, targetSHA))
	} else if freeze.FrozenUntilNewSHA && freeze.LastRolledBackSHA == targetSHA {
		out = append(out, reasonText(reasonFrozenOnSHA))
	}
	return out
}

func EvaluateSignals(in contracts.SignalInput, policy contracts.RollbackPolicyConfig) contracts.SignalDecision {
	errDiff := in.CanaryErrorRatio - in.StableErrorRatio
	latRatio := computeLatencyRatio(in.CanaryP99Ms, in.StableP99Ms)
	if in.SignalErrored {
		return buildErrorSignalDecision(in, policy, errDiff, latRatio)
	}
	if in.ProbeFailed {
		return signalDecision(contracts.VerdictFailed, reasonProbeFailed, [2]float64{errDiff, latRatio}, [2]bool{true, false})
	}
	if in.PodUnhealthy {
		return signalDecision(contracts.VerdictFailed, reasonPodUnhealthy, [2]float64{errDiff, latRatio}, [2]bool{true, false})
	}
	if in.SampleSize < policy.MinSample && !in.SyntheticProbesConfigured {
		return signalDecision(contracts.VerdictInconclusive, reasonInsufficientSample, [2]float64{errDiff, latRatio}, [2]bool{false, true})
	}
	if errDiff > policy.ErrDelta {
		return signalDecision(contracts.VerdictFailed, reasonErrorDelta, [2]float64{errDiff, latRatio}, [2]bool{true, false}, errDiff, policy.ErrDelta)
	}
	if policy.LatRatio > 0 && latRatio > policy.LatRatio {
		return signalDecision(contracts.VerdictFailed, reasonLatencyRatio, [2]float64{errDiff, latRatio}, [2]bool{true, false}, latRatio, policy.LatRatio)
	}
	if dec, hit := evaluateExtendedSignals(in, policy, [2]float64{errDiff, latRatio}); hit {
		return dec
	}
	return signalDecision(contracts.VerdictSuccessful, reasonSignalsWithinTolerance, [2]float64{errDiff, latRatio}, [2]bool{false, false})
}

func evaluateExtendedSignals(in contracts.SignalInput, policy contracts.RollbackPolicyConfig, ratios [2]float64) (contracts.SignalDecision, bool) {
	if policy.SaturationMax > 0 {
		if in.SaturationErrored || !in.SaturationObserved {
			return signalDecision(contracts.VerdictInconclusive, reasonSaturationMissing, ratios, [2]bool{false, true}), true
		}
		if in.CanarySaturation > policy.SaturationMax {
			return signalDecision(contracts.VerdictFailed, reasonSaturation, ratios, [2]bool{true, false}, in.CanarySaturation, policy.SaturationMax), true
		}
	}
	if policy.SLOTarget > 0 {
		if dec, hit := evaluateSegmentSLO(in.SLOSegments, policy, ratios); hit {
			return dec, true
		}
	}
	if policy.Soak > 0 && time.Duration(in.SoakElapsedSeconds)*time.Second < policy.Soak {
		return signalDecision(contracts.VerdictInconclusive, reasonSoakIncomplete, ratios, [2]bool{false, true}), true
	}
	return contracts.SignalDecision{}, false
}

func evaluateSegmentSLO(segments []contracts.SegmentSLO, policy contracts.RollbackPolicyConfig, ratios [2]float64) (contracts.SignalDecision, bool) {
	budget := 1 - policy.SLOTarget
	byName := make(map[string]contracts.SegmentSLO, len(segments))
	for _, seg := range segments {
		byName[seg.Segment] = seg
	}
	missing := ""
	for _, name := range policy.SLOSegments {
		seg, ok := byName[name]
		if !ok || !seg.Observed || seg.Errored {
			missing = firstNonEmpty(missing, name)
			continue
		}
		short, long := seg.ShortErrorRatio/budget, seg.LongErrorRatio/budget
		if short > policy.SLOFastBurn && long > policy.SLOSlowBurn {
			return signalDecision(contracts.VerdictFailed, reasonSLOBurn, ratios, [2]bool{true, false}, name, short, long, policy.SLOFastBurn, policy.SLOSlowBurn), true
		}
	}
	if missing != "" {
		return signalDecision(contracts.VerdictInconclusive, reasonSLOMissing, ratios, [2]bool{false, true}, missing), true
	}
	return contracts.SignalDecision{}, false
}

func firstNonEmpty(cur, next string) string {
	if cur != "" {
		return cur
	}
	return next
}

func EvaluateFirstDeploy(in contracts.PreflightInput, now time.Time, policy contracts.RollbackPolicyConfig) []string {
	if !in.FirstDeploy {
		return nil
	}
	if in.ApprovedByRole != "" && in.ApprovedByRole == policy.FirstDeployRole {
		return nil
	}
	if !in.ApprovalRequestedAt.IsZero() && now.Sub(in.ApprovalRequestedAt) > policy.FirstDeployWait {
		return []string{reasonText(reasonFirstDeployTimeout)}
	}
	return []string{reasonText(reasonFirstDeployUnapproved, policy.FirstDeployRole)}
}

func EvaluateCorrelation(events []contracts.RollbackEvent, now time.Time, policy contracts.RollbackPolicyConfig) (bool, string) {
	services := map[string]struct{}{}
	for _, ev := range events {
		if now.Sub(ev.CreatedAt) <= policy.CorrelationWindow {
			services[ev.ServiceName] = struct{}{}
		}
	}
	if policy.CorrelationMin > 1 && len(services) >= policy.CorrelationMin {
		return true, reasonText(reasonCorrelated, len(services))
	}
	return false, ""
}

func ProbesHealthy(res contracts.ProbeResult, policy contracts.RollbackPolicyConfig) bool {
	return res.Total > 0 && float64(res.Succeeded)/float64(res.Total) >= policy.ProbeThreshold
}

func EvaluateGitSync(startedAt, now time.Time, policy contracts.RollbackPolicyConfig) (contracts.PageOutcome, string) {
	if policy.GitSyncWindow > 0 && now.Sub(startedAt) > policy.GitSyncWindow {
		return contracts.PageOutcomeOnCall, reasonText(reasonGitSyncExceeded)
	}
	return contracts.PageOutcomeNone, ""
}

func signalDecision(verdict contracts.SignalVerdict, code reasonCode, ratios [2]float64, abortPause [2]bool, args ...any) contracts.SignalDecision {
	return contracts.SignalDecision{
		Verdict: verdict, ShouldAbort: abortPause[0], PauseForHuman: abortPause[1],
		Reason: reasonText(code, args...), RuleID: reasonRule(code),
		ErrorRatioDiff: ratios[0], LatencyRatio: ratios[1],
	}
}

func buildErrorSignalDecision(in contracts.SignalInput, policy contracts.RollbackPolicyConfig, errDiff, latRatio float64) contracts.SignalDecision {
	shouldAbort := in.ConsecutiveErrors > policy.ConsecutiveErrMax
	return signalDecision(contracts.VerdictError, reasonSignalErrored, [2]float64{errDiff, latRatio}, [2]bool{shouldAbort, !shouldAbort})
}

func EvaluateInconclusiveTimeout(pausedAt, now time.Time, policy contracts.RollbackPolicyConfig) contracts.SignalDecision {
	if policy.InconclusiveMax > 0 && now.Sub(pausedAt) >= policy.InconclusiveMax {
		return signalDecision(contracts.VerdictInconclusive, reasonInconclusiveTimeout, [2]float64{}, [2]bool{true, false})
	}
	return signalDecision(contracts.VerdictInconclusive, reasonInconclusivePaused, [2]float64{}, [2]bool{false, true})
}

func EvaluateSharedDependency(decision contracts.SignalDecision, peers []contracts.PeerSample, policy contracts.RollbackPolicyConfig) contracts.SignalDecision {
	if !decision.ShouldAbort || decision.RuleID != contracts.RuleIDRB07 {
		return decision
	}
	degraded := countDegradedPeers(peers, policy.PeerErrThreshold)
	if degraded < policy.PeerMinDegraded {
		return decision
	}
	paused := signalDecision(contracts.VerdictInconclusive, reasonSharedDependency, [2]float64{decision.ErrorRatioDiff, decision.LatencyRatio}, [2]bool{false, true}, degraded)
	return paused
}

func countDegradedPeers(peers []contracts.PeerSample, threshold float64) int {
	degraded := 0
	for _, peer := range peers {
		if peer.ErrorRatio >= threshold {
			degraded++
		}
	}
	return degraded
}

func PlanForensicArtifacts(heapDumpApprovedBy string) []contracts.ForensicArtifact {
	plan := []contracts.ForensicArtifact{contracts.ForensicArtifactLogs, contracts.ForensicArtifactTraces, contracts.ForensicArtifactProfiles}
	if strings.TrimSpace(heapDumpApprovedBy) != "" {
		plan = append(plan, contracts.ForensicArtifactHeapDump)
	}
	return plan
}

func QuarantineExpired(pod contracts.QuarantinedPod, now time.Time) bool {
	return !pod.ExpiresAt.IsZero() && !now.Before(pod.ExpiresAt)
}

func ForensicCaptureComplete(plan, captured []contracts.ForensicArtifact) bool {
	for _, want := range plan {
		if !slices.Contains(captured, want) {
			return false
		}
	}
	return len(plan) > 0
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
		return false, false, reasonText(reasonUnreadableWrites)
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
