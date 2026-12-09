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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
)

type eventRecordingRepo struct {
	ports.RepositoryPort
	events []string
}

func (r *eventRecordingRepo) UpdateRollbackStatus(ctx context.Context, ev contracts.RollbackEvent, eventType string) error {
	r.events = append(r.events, eventType)
	return r.RepositoryPort.UpdateRollbackStatus(ctx, ev, eventType)
}

func TestReconcileGitPagesWhenSyncWindowExceeded(t *testing.T) {
	ctx := context.Background()
	repo := &eventRecordingRepo{RepositoryPort: adapters.NewMemoryRepositoryAdapter()}
	fk := adapters.NewFakeControlPlaneAdapter()
	clock := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	pol := testPolicy()
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: pol, Wait: noWait, Spawn: runInline,
		NowFunc: func() time.Time { return clock },
	})
	ev, err := svc.TriggerRollback(ctx, contracts.TriggerRollbackInput{
		TenantID: "t-1", ServiceName: "payments-api", RolloutID: "r-1",
		AbortedSHA: "aaaa1111", TargetSHA: "bbbb2222", Mode: contracts.RollbackModeCanaryAbort, Reason: "regression",
	})
	if err != nil {
		t.Fatalf("trigger: %v", err)
	}
	reconcile := func(at time.Time) contracts.RollbackEvent {
		clock = at
		out, rErr := svc.ReconcileGit(ctx, contracts.ReconcileGitInput{
			TenantID: "t-1", PublicID: ev.PublicID, RevertPRURL: "https://git.internal/pr/1",
			MergedSHA: "bbbb2222", ArgoCDSyncedSHA: "cccc3333", RolloutHealthy: false,
		})
		if rErr != nil {
			t.Fatalf("reconcile: %v", rErr)
		}
		return out
	}
	within := reconcile(clock.Add(pol.GitSyncWindow - time.Second))
	if within.PageOutcome != contracts.PageOutcomeNone {
		t.Fatalf("no page expected inside the window: %+v", within)
	}
	late := reconcile(clock.Add(pol.GitSyncWindow + time.Minute))
	if late.PageOutcome != contracts.PageOutcomeOnCall {
		t.Fatalf("page expected after the window: %+v", late)
	}
	if got := repo.events[len(repo.events)-1]; got != string(contracts.LedgerEventGitSyncPage) {
		t.Fatalf("outbox event = %q", got)
	}
}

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

func TestHTTPFeatureFlagAdapterConformance(t *testing.T) {
	var got struct {
		TenantID, ServiceName string
		Flags                 []string
	}
	var auth string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	var port ports.FeatureFlagPort = adapters.NewHTTPFeatureFlagAdapter(srv.URL, "tok", 2*time.Second)
	if err := port.DisableFlags(context.Background(), "t-1", "svc", []string{"f1", "f2"}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if auth != "Bearer tok" || got.TenantID != "t-1" || got.ServiceName != "svc" || len(got.Flags) != 2 {
		t.Fatalf("auth=%q body=%+v", auth, got)
	}
	for _, s := range []int{401, 429, 503, 422} {
		status = s
		if err := port.DisableFlags(context.Background(), "t-1", "svc", []string{"f1"}); err == nil {
			t.Fatalf("status %d must fail", s)
		}
	}
}

func TestGitLabGitRevertAdapterConformance(t *testing.T) {
	var gotPath, gotToken string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotToken = r.URL.EscapedPath(), r.Header.Get("PRIVATE-TOKEN")
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"web_url":"https://gitlab.example.test/org/repo/-/merge_requests/3"}`))
	}))
	t.Cleanup(srv.Close)
	var port ports.GitRevertPort = adapters.NewGitLabGitRevertAdapter(srv.URL, "tok", "org/repo", "release", 2*time.Second)
	url, err := port.OpenSignedRevertPR(context.Background(), contracts.TriggerRollbackInput{ServiceName: "svc", AbortedSHA: "abc123"})
	if err != nil || url != "https://gitlab.example.test/org/repo/-/merge_requests/3" {
		t.Fatalf("url=%q err=%v", url, err)
	}
	if gotPath != "/api/v4/projects/org%2Frepo/merge_requests" || gotToken != "tok" || body["target_branch"] != "release" || body["source_branch"] != "revert-abc123" {
		t.Fatalf("path=%q token=%q body=%v", gotPath, gotToken, body)
	}
	for _, tc := range []struct {
		status int
		body   string
	}{{401, `{}`}, {429, `{}`}, {502, `{}`}, {422, `{}`}, {201, `{}`}, {201, `nope`}} {
		bad := serveBody(t, tc.status, tc.body)
		a := adapters.NewGitLabGitRevertAdapter(bad.URL, "tok", "org/repo", "main", 2*time.Second)
		if u, e := a.OpenSignedRevertPR(context.Background(), contracts.TriggerRollbackInput{ServiceName: "svc", AbortedSHA: "abc123"}); e == nil || u != "" {
			t.Fatalf("status %d body %q must fail, got %q", tc.status, tc.body, u)
		}
	}
}
