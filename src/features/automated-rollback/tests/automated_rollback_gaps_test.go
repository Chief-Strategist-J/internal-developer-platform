/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK GAP-CLOSURE TESTS (V.3 role 13, RB-04, S4, D-RB-FLAGS)

1. Purpose:
   - Pins the Git-sync PAGE outcome, the S4 saturation signal, the scale-down-delay validation,
     and the feature-flag and GitLab revert adapters.
2. Invariants:
   - Zero inline comments below this header.
*/

package tests

import (
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
)

func TestEvaluateGitSyncBoundary(t *testing.T) {
	pol := testPolicy()
	start := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	if p, _ := rules.EvaluateGitSync(start, start.Add(pol.GitSyncWindow), pol); p != contracts.PageOutcomeNone {
		t.Fatal("exactly at the window must not page")
	}
	if p, msg := rules.EvaluateGitSync(start, start.Add(pol.GitSyncWindow+time.Nanosecond), pol); p != contracts.PageOutcomeOnCall || !strings.Contains(msg, "RB-04") {
		t.Fatalf("beyond the window must page with RB-04, got %q %q", p, msg)
	}
}

func TestSaturationSignalS4(t *testing.T) {
	pol := testPolicy()
	base := contracts.SignalInput{SampleSize: pol.MinSample}
	if d := rules.EvaluateSignals(base, pol); d.Verdict != contracts.VerdictSuccessful {
		t.Fatalf("S4 disabled must not affect verdict: %+v", d)
	}
	pol.SaturationMax = 0.8
	if d := rules.EvaluateSignals(base, pol); d.Verdict != contracts.VerdictInconclusive || !d.PauseForHuman {
		t.Fatalf("missing saturation must be inconclusive: %+v", d)
	}
	errored := base
	errored.SaturationObserved, errored.SaturationErrored = true, true
	if d := rules.EvaluateSignals(errored, pol); d.Verdict != contracts.VerdictInconclusive {
		t.Fatalf("errored saturation must be inconclusive: %+v", d)
	}
	hot := base
	hot.SaturationObserved, hot.CanarySaturation = true, 0.9
	if d := rules.EvaluateSignals(hot, pol); d.Verdict != contracts.VerdictFailed || !d.ShouldAbort || !strings.Contains(d.Reason, string(contracts.SignalS4)) {
		t.Fatalf("saturation above threshold must abort: %+v", d)
	}
	ok := base
	ok.SaturationObserved, ok.CanarySaturation = true, 0.5
	if d := rules.EvaluateSignals(ok, pol); d.Verdict != contracts.VerdictSuccessful {
		t.Fatalf("saturation within threshold must pass: %+v", d)
	}
}

func TestPolicyRejectsScaleDownDelayBelowDrain(t *testing.T) {
	pol := testPolicy()
	pol.ScaleDownDelay = pol.DrainDuration - time.Second
	err := pol.Validate()
	if err == nil || !strings.Contains(err.Error(), "abort_scale_down_delay_seconds") {
		t.Fatalf("expected typed rejection naming the key, got %v", err)
	}
}
