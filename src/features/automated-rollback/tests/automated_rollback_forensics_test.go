/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK FORENSICS, PEER CHECK & FLAG TESTS (V.3 role 13, OB-90, OB-91)

1. Purpose:
   - Verifies D-RB-QUARANTINE (capture then delete, heap dump only with approval), D-RB-EXTERNAL (shared-dependency pause)
     and D-RB-FLAGS (flag step never blocks completion, never marks REVERTED) through the real service pipeline.
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"testing"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
)

func forensicTrigger(approver string, flags []string) contracts.TriggerRollbackInput {
	return contracts.TriggerRollbackInput{
		TenantID: newTenant(), ServiceName: "svc", RolloutID: "r-1", AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222",
		Mode: contracts.RollbackModeCanaryAbort, Reason: "regression", QuarantinePod: true,
		HeapDumpApprovedBy: approver, FeatureFlags: flags,
	}
}

func TestRules_ForensicPlanAndCompleteness(t *testing.T) {
	if plan := rules.PlanForensicArtifacts("  "); len(plan) != 3 {
		t.Fatalf("blank approver must not add the heap dump: %v", plan)
	}
	plan := rules.PlanForensicArtifacts("secops")
	if len(plan) != 4 || plan[3] != contracts.ForensicArtifactHeapDump {
		t.Fatalf("approved incident adds the heap dump: %v", plan)
	}
	if rules.ForensicCaptureComplete(plan, plan[:3]) || !rules.ForensicCaptureComplete(plan, plan) || rules.ForensicCaptureComplete(nil, nil) {
		t.Fatal("completeness must require every planned artifact and a non-empty plan")
	}
}

func peerPolicy() contracts.RollbackPolicyConfig {
	p := testPolicy()
	p.PeerErrThreshold, p.PeerMinDegraded = 0.05, 2
	return p
}

func failedDecision() contracts.SignalDecision {
	return rules.EvaluateSignals(contracts.SignalInput{SampleSize: 500, CanaryErrorRatio: 0.2, StableErrorRatio: 0.01}, peerPolicy())
}

func TestRules_SharedDependencyPausesInsteadOfAborting(t *testing.T) {
	failed := failedDecision()
	if !failed.ShouldAbort {
		t.Fatalf("precondition: canary regression aborts: %+v", failed)
	}
	degraded := []contracts.PeerSample{{Service: "a", ErrorRatio: 0.2}, {Service: "b", ErrorRatio: 0.3}}
	got := rules.EvaluateSharedDependency(failed, degraded, peerPolicy())
	if got.ShouldAbort || !got.PauseForHuman || got.RuleID != contracts.RuleIDEC02 {
		t.Fatalf("shared-cause outage must pause, not abort: %+v", got)
	}
	healthy := []contracts.PeerSample{{Service: "a", ErrorRatio: 0.2}, {Service: "b", ErrorRatio: 0.001}}
	if kept := rules.EvaluateSharedDependency(failed, healthy, peerPolicy()); !kept.ShouldAbort {
		t.Fatalf("fewer degraded peers than the minimum keeps the abort: %+v", kept)
	}
	unhealthy := rules.EvaluateSignals(contracts.SignalInput{SampleSize: 500, PodUnhealthy: true}, peerPolicy())
	if kept := rules.EvaluateSharedDependency(unhealthy, degraded, peerPolicy()); !kept.ShouldAbort {
		t.Fatalf("a crashing canary pod is never blamed on a dependency: %+v", kept)
	}
}

func signalInputWithDependency() contracts.SignalInput {
	return contracts.SignalInput{
		TenantID: newTenant(), ServiceName: "svc", RolloutID: "r-1", CanarySHA: "aaaa1111", StableSHA: "bbbb2222",
		SampleSize: 500, CanaryErrorRatio: 0.2, StableErrorRatio: 0.01, Dependency: "payments-db",
	}
}

func TestSchema_ForensicKeyFlagAndApprovalValidation(t *testing.T) {
	if key, err := contracts.ForensicObjectKey("tenant-1", "rbevt_0123456789abcdef01234567", contracts.ForensicArtifactLogs); err != nil || key != "tenants/tenant-1/rollbacks/rbevt_0123456789abcdef01234567/logs.txt" {
		t.Fatalf("unexpected key %q err=%v", key, err)
	}
	if _, err := contracts.ForensicObjectKey("../other", "rbevt_0123456789abcdef01234567", contracts.ForensicArtifactLogs); err == nil {
		t.Fatal("a tenant id with path traversal must be rejected")
	}
	in := forensicTrigger("", []string{"bad flag!"})
	if _, err := contracts.ValidateTriggerRollbackInput(in); err == nil {
		t.Fatal("a flag name outside the identifier pattern must be rejected")
	}
	in = forensicTrigger("secops", []string{"f1", "f1"})
	in.QuarantinePod = false
	if _, err := contracts.ValidateTriggerRollbackInput(in); err == nil {
		t.Fatal("a heap dump approval without a forensic pod must be rejected")
	}
	in.QuarantinePod = true
	clean, err := contracts.ValidateTriggerRollbackInput(in)
	if err != nil || len(clean.FeatureFlags) != 1 {
		t.Fatalf("duplicate flags collapse to one: %+v err=%v", clean, err)
	}
}
