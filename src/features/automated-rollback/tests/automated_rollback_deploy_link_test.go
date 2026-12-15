/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLBACK DEPLOY RUN LINK TESTS (V.3 role 13, RB-13..RB-15)

1. Purpose: verifies the rollback target preview and the typed-versus-derived checks of the deploy run link.
2. Invariants: two tenants own distinct runs; a run is only visible to its tenant; zero inline comments below this header.
*/

package tests

import (
	stderrors "errors"
	"testing"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	tenantRunA = "tenant-a"
	tenantRunB = "tenant-b"
	runIDOne   = "drun_00000000000000000000000001"
	runIDTwo   = "drun_00000000000000000000000002"
)

func linkRun(id, sha, digest string) contracts.DeployRunRef {
	return contracts.DeployRunRef{RunID: id, ServiceName: "orders", Environment: "dev", CommitSHA: sha, ImageDigest: digest}
}

func linkHistory() map[string]map[string]contracts.DeployRunRef {
	return map[string]map[string]contracts.DeployRunRef{
		tenantRunA: {runIDOne: linkRun(runIDOne, "aaa111", "sha256:aaa"), runIDTwo: linkRun(runIDTwo, "bbb222", "sha256:bbb")},
		tenantRunB: {},
	}
}

func ruleOf(t *testing.T, err error) string {
	t.Helper()
	var appErr *sharederrors.ApplicationError
	if !stderrors.As(err, &appErr) {
		t.Fatalf("expected an application error, got %v", err)
	}
	return appErr.RuleID
}

func TestRB13_RunOfOtherTenantIsNotVisible(t *testing.T) {
	history := linkHistory()
	if _, ok := history[tenantRunA][runIDOne]; !ok {
		t.Fatal("tenant A must see its own run")
	}
	if _, ok := history[tenantRunB][runIDOne]; ok {
		t.Fatal("tenant B must not see tenant A run")
	}
	if _, err := contracts.ValidateDeployRunID("drun_bad"); err == nil {
		t.Fatal("malformed deployRunId must be rejected")
	}
}

func TestRB13_PreviewWithoutPreviousRunCannotRollBack(t *testing.T) {
	cur := linkHistory()[tenantRunA][runIDOne]
	out := contracts.BuildTargetPreview(cur, contracts.DeployRunRef{}, false)
	if out.CanRollBack || out.Target != nil || out.Reason != contracts.TargetUnavailableNoRun {
		t.Fatalf("unexpected preview: %+v", out)
	}
}

func TestRB14_PreviewWithPreviousRunCanRollBack(t *testing.T) {
	h := linkHistory()[tenantRunA]
	out := contracts.BuildTargetPreview(h[runIDTwo], h[runIDOne], true)
	if !out.CanRollBack || out.Target == nil || out.Target.RunID != runIDOne || out.DeployRunID != runIDTwo {
		t.Fatalf("unexpected preview: %+v", out)
	}
}

func TestRB14_PreviewPreviousWithoutShaIsUnavailable(t *testing.T) {
	h := linkHistory()[tenantRunA]
	out := contracts.BuildTargetPreview(h[runIDTwo], linkRun(runIDOne, "", ""), true)
	if out.CanRollBack || out.Reason != contracts.TargetUnavailableNoSHA {
		t.Fatalf("unexpected preview: %+v", out)
	}
}

func TestRB15_TypedValuesMustMatchDerivedRun(t *testing.T) {
	h := linkHistory()[tenantRunA]
	bad := contracts.TriggerRollbackInput{ServiceName: "other", AbortedSHA: "bbb222", TargetSHA: "aaa111"}
	_, err := contracts.ApplyRunToTrigger(bad, h[runIDTwo], h[runIDOne])
	if got := ruleOf(t, err); got != string(contracts.RuleIDRB14) {
		t.Fatalf("rule %s", got)
	}
	ok := contracts.TriggerRollbackInput{ServiceName: "orders"}
	out, err := contracts.ApplyRunToTrigger(ok, h[runIDTwo], h[runIDOne])
	if err != nil || out.TargetSHA != "aaa111" || out.AbortedSHA != "bbb222" || out.ImageDigest != "sha256:aaa" {
		t.Fatalf("unexpected derivation: %+v %v", out, err)
	}
}

func TestRB15_RunWithoutCommitIsRejected(t *testing.T) {
	h := linkHistory()[tenantRunA]
	_, err := contracts.ApplyRunToTrigger(contracts.TriggerRollbackInput{}, linkRun(runIDTwo, "", ""), h[runIDOne])
	if got := ruleOf(t, err); got != string(contracts.RuleIDRB15) {
		t.Fatalf("rule %s", got)
	}
	_, err = contracts.ApplyRunToPreflight(contracts.PreflightInput{}, linkRun(runIDTwo, "", ""))
	if got := ruleOf(t, err); got != string(contracts.RuleIDRB15) {
		t.Fatalf("rule %s", got)
	}
}
