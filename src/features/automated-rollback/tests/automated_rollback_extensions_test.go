/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK EXTENSION TESTS (V.3 role 13, S5, EC-R11, EC-R12, RB-06, RB-12)

1. Purpose:
   - Pins segmented SLO burn (S5, EC-R11), soak (EC-R12), synthetic probes, first-deploy gate,
     cross-service correlation, and the probe and notifier adapters.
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

func sloPolicy() contracts.RollbackPolicyConfig {
	p := testPolicy()
	p.SLOTarget, p.SLOFastBurn, p.SLOSlowBurn = 0.999, 14.4, 6
	p.SLOShortWindow, p.SLOLongWindow = time.Hour, 6*time.Hour
	p.SLOSegments = []string{"region", "tenant_class"}
	return p
}

func healthySegments() []contracts.SegmentSLO {
	return []contracts.SegmentSLO{
		{Segment: "region", Observed: true, ShortErrorRatio: 0.0001, LongErrorRatio: 0.0001},
		{Segment: "tenant_class", Observed: true, ShortErrorRatio: 0.0001, LongErrorRatio: 0.0001},
	}
}

func TestSLOSegmentsBurnMissingAndHealthy(t *testing.T) {
	pol := sloPolicy()
	in := contracts.SignalInput{SampleSize: pol.MinSample, SLOSegments: healthySegments()}
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictSuccessful {
		t.Fatalf("healthy segments must pass: %+v", d)
	}
	burn := healthySegments()
	burn[0].ShortErrorRatio, burn[0].LongErrorRatio = 0.02, 0.01
	in.SLOSegments = burn
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictFailed || !d.ShouldAbort || d.RuleID != contracts.RuleIDEC11 {
		t.Fatalf("burning segment must abort: %+v", d)
	}
	fastOnly := healthySegments()
	fastOnly[0].ShortErrorRatio = 0.02
	in.SLOSegments = fastOnly
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictSuccessful {
		t.Fatalf("multiwindow requires both windows: %+v", d)
	}
	in.SLOSegments = healthySegments()[:1]
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictInconclusive || !d.PauseForHuman {
		t.Fatalf("missing segment must be inconclusive: %+v", d)
	}
	errored := healthySegments()
	errored[1].Errored = true
	in.SLOSegments = errored
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictInconclusive {
		t.Fatalf("errored segment must be inconclusive: %+v", d)
	}
}

func TestSoakHoldsPromotionUntilElapsed(t *testing.T) {
	pol := testPolicy()
	pol.Soak = 30 * time.Minute
	in := contracts.SignalInput{SampleSize: pol.MinSample, SoakElapsedSeconds: 60}
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictInconclusive || d.RuleID != contracts.RuleIDEC12 {
		t.Fatalf("soak incomplete must hold: %+v", d)
	}
	in.SoakElapsedSeconds = int(pol.Soak / time.Second)
	if d := rules.EvaluateSignals(in, pol); d.Verdict != contracts.VerdictSuccessful {
		t.Fatalf("soak elapsed must pass: %+v", d)
	}
}

func TestFirstDeployGate(t *testing.T) {
	pol := testPolicy()
	pol.FirstDeployRole, pol.FirstDeployWait = "platform-oncall", 30*time.Minute
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	if r := rules.EvaluateFirstDeploy(contracts.PreflightInput{}, now, pol); len(r) != 0 {
		t.Fatalf("non-first deploy is not gated: %v", r)
	}
	if r := rules.EvaluateFirstDeploy(contracts.PreflightInput{FirstDeploy: true}, now, pol); len(r) != 1 || !strings.Contains(r[0], "platform-oncall") {
		t.Fatalf("unapproved first deploy must block: %v", r)
	}
	if r := rules.EvaluateFirstDeploy(contracts.PreflightInput{FirstDeploy: true, ApprovedByRole: "platform-oncall"}, now, pol); len(r) != 0 {
		t.Fatalf("approved first deploy must pass: %v", r)
	}
	if r := rules.EvaluateFirstDeploy(contracts.PreflightInput{FirstDeploy: true, ApprovedByRole: "intern"}, now, pol); len(r) != 1 {
		t.Fatalf("wrong role must block: %v", r)
	}
	late := contracts.PreflightInput{FirstDeploy: true, ApprovalRequestedAt: now.Add(-time.Hour)}
	if r := rules.EvaluateFirstDeploy(late, now, pol); len(r) != 1 || !strings.Contains(r[0], "timeout") {
		t.Fatalf("timed-out approval must block with timeout reason: %v", r)
	}
}

func TestServiceFirstDeployFailsClosedWithoutApproverConfig(t *testing.T) {
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Policy: testPolicy(), Wait: noWait})
	_, err := svc.EvaluatePreflight(context.Background(), contracts.PreflightInput{ServiceName: "svc", TargetSHA: "abcdef12", FirstDeploy: true, AllCanaryStepsHaveAnalysis: true, StableHealthy: true})
	if err == nil {
		t.Fatal("first-deploy gate without approver role/timeout must fail closed")
	}
	pol := testPolicy()
	pol.FirstDeployRole, pol.FirstDeployWait = "platform-oncall", time.Minute
	svc = service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Policy: pol, Wait: noWait})
	dec, err := svc.EvaluatePreflight(context.Background(), contracts.PreflightInput{ServiceName: "svc", TargetSHA: "abcdef12", FirstDeploy: true, AllCanaryStepsHaveAnalysis: true, StableHealthy: true})
	if err != nil || dec.Allowed || dec.Path != contracts.PathBlocked {
		t.Fatalf("unapproved first deploy must be blocked: %+v err=%v", dec, err)
	}
}

type fakeProbe struct {
	res contracts.ProbeResult
	err error
}

func (f fakeProbe) RunProbes(context.Context, string, string, string) (contracts.ProbeResult, error) {
	return f.res, f.err
}

func TestSyntheticProbesDriveLowTrafficVerdict(t *testing.T) {
	pol := testPolicy()
	pol.ProbeThreshold = 0.95
	in := contracts.SignalInput{TenantID: "t-1", ServiceName: "svc", RolloutID: "r1", CanarySHA: "abcdef12", StableSHA: "fedcba21", SampleSize: 1}
	run := func(p ports.ProbePort) contracts.SignalDecision {
		svc := service.NewAutomatedRollbackService(service.ServiceDeps{Repo: adapters.NewMemoryRepositoryAdapter(), Policy: pol, Probe: p, Wait: noWait})
		d, err := svc.EvaluateSignals(context.Background(), in)
		if err != nil {
			t.Fatalf("evaluate: %v", err)
		}
		return d
	}
	if d := run(fakeProbe{res: contracts.ProbeResult{Total: 5, Succeeded: 5}}); d.Verdict != contracts.VerdictSuccessful {
		t.Fatalf("healthy probes cover low traffic: %+v", d)
	}
	if d := run(fakeProbe{res: contracts.ProbeResult{Total: 5, Succeeded: 3}}); d.Verdict != contracts.VerdictFailed || !d.ShouldAbort {
		t.Fatalf("failing probes must abort: %+v", d)
	}
	if d := run(fakeProbe{err: context.DeadlineExceeded}); d.Verdict != contracts.VerdictError {
		t.Fatalf("probe error must never pass: %+v", d)
	}
	if d := run(nil); d.Verdict != contracts.VerdictInconclusive {
		t.Fatalf("no probes, low traffic: inconclusive, got %+v", d)
	}
}

type captureNotifier struct{ got []contracts.Notification }

func (c *captureNotifier) Notify(_ context.Context, n contracts.Notification) error {
	c.got = append(c.got, n)
	return nil
}

type outboxRepo struct {
	ports.RepositoryPort
	events []string
}

func (r *outboxRepo) AppendOutboxEvent(_ context.Context, _, _, eventType string, _ any) error {
	r.events = append(r.events, eventType)
	return nil
}

func TestCrossServiceCorrelationRaisesPlatformIncident(t *testing.T) {
	ctx := context.Background()
	repo := &outboxRepo{RepositoryPort: adapters.NewMemoryRepositoryAdapter()}
	notifier := &captureNotifier{}
	pol := testPolicy()
	pol.CorrelationWindow, pol.CorrelationMin = 10*time.Minute, 3
	fk := adapters.NewFakeControlPlaneAdapter()
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: pol, Wait: noWait, Spawn: runInline, Notifier: notifier,
	})
	for i, name := range []string{"svc-a", "svc-b", "svc-c"} {
		_, err := svc.TriggerRollback(ctx, contracts.TriggerRollbackInput{
			TenantID: "t-1", ServiceName: name, RolloutID: "r-" + name, AbortedSHA: "aaaa111" + string(rune('1'+i)),
			TargetSHA: "bbbb2222", Mode: contracts.RollbackModeCanaryAbort, Reason: "regression",
		})
		if err != nil {
			t.Fatalf("trigger %s: %v", name, err)
		}
		want := 0
		if i == 2 {
			want = 1
		}
		if len(repo.events) != want {
			t.Fatalf("after %d services incidents = %d, want %d", i+1, len(repo.events), want)
		}
	}
	if repo.events[0] != string(contracts.LedgerEventPlatformIncident) || len(notifier.got) != 1 || notifier.got[0].RuleID != contracts.RuleIDRB06 {
		t.Fatalf("incident event and page expected: %v %+v", repo.events, notifier.got)
	}
}

func TestPagerDutyAndWebhookNotifierConformance(t *testing.T) {
	var gotBody map[string]any
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)
	n := contracts.Notification{TenantID: "t-1", ServiceName: "svc", PublicID: "rbevt_1", Summary: "s", RuleID: contracts.RuleIDRB04, RevertPRURL: "https://git/pr/1", ForensicBundle: "s3://b/k"}
	var pd ports.NotifierPort = adapters.NewPagerDutyNotifierAdapter(srv.URL, "rk", 2*time.Second)
	if err := pd.Notify(context.Background(), n); err != nil {
		t.Fatalf("pagerduty: %v", err)
	}
	links, _ := gotBody["links"].([]any)
	if gotBody["routing_key"] != "rk" || gotBody["event_action"] != "trigger" || gotBody["dedup_key"] != "rbevt_1" || len(links) != 2 {
		t.Fatalf("pagerduty body = %+v", gotBody)
	}
	var wh ports.NotifierPort = adapters.NewWebhookNotifierAdapter(srv.URL, "sek", 2*time.Second)
	if err := wh.Notify(context.Background(), n); err != nil {
		t.Fatalf("webhook: %v", err)
	}
	if gotAuth != "Bearer sek" || gotBody["revertPrUrl"] != "https://git/pr/1" || gotBody["forensicBundleRef"] != "s3://b/k" {
		t.Fatalf("auth=%q body=%+v", gotAuth, gotBody)
	}
	bad := adapters.NewWebhookNotifierAdapter(serveBody(t, 503, `{}`).URL, "sek", 2*time.Second)
	if err := bad.Notify(context.Background(), n); err == nil {
		t.Fatal("5xx must fail")
	}
}

func TestHTTPProbeAdapterCountsSuccesses(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls%2 == 0 {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)
	var port ports.ProbePort = adapters.NewHTTPProbeAdapter(adapters.ProbeSettings{URL: srv.URL, Count: 4, Interval: time.Millisecond, Timeout: time.Second}, noWait)
	res, err := port.RunProbes(context.Background(), "t", "s", "r")
	if err != nil || res.Total != 4 || res.Succeeded != 2 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestPolicyValidatorsFailClosed(t *testing.T) {
	var p contracts.RollbackPolicyConfig
	if p.ValidateSLO() == nil || p.ValidateFirstDeploy() == nil || p.ValidateCorrelation() == nil {
		t.Fatal("empty policy must fail closed")
	}
	p = sloPolicy()
	p.SLOLongWindow = p.SLOShortWindow
	if p.ValidateSLO() == nil {
		t.Fatal("long window must exceed short window")
	}
}
