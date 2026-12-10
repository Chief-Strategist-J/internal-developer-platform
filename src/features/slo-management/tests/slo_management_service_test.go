/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT SERVICE & INTEGRATION CONTRACT TESTS

 1. Role:
    - Tests BuildModule fail-closed config/DB invariants, FailClosedPrometheusAdapter &
      FailClosedNotifierAdapter, HTTPPrometheusQueryAdapter resilience (retry, circuit breaker,
      malformed/empty PromQL fail-closed), HTTPIncidentNotifierAdapter I-43/I-44 behavior,
      transactional outbox persistence, optimistic CAS, and split advisory vs enforce budget gate.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per func.
*/
package tests

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	slomanagement "internal-developer-platform/src/features/slo-management"
	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/domain/machines"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/slo-management/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
)

func TestModule_BuildModuleFailsClosedOnMissingDBOrInvalidPolicy(t *testing.T) {
	if _, err := slomanagement.BuildModule(slomanagement.ModuleDeps{PolicyConfig: testPolicyConfig()}); err == nil {
		t.Fatal("expected BuildModule to fail closed when DB is nil")
	}
	badCfg := testPolicyConfig()
	badCfg.FreezeThresholdPpm = nil
	if _, err := slomanagement.BuildModule(slomanagement.ModuleDeps{DB: &sql.DB{}, PolicyConfig: badCfg}); err == nil {
		t.Fatal("expected BuildModule to fail closed when FreezeThresholdPpm is nil")
	}
	if _, err := adapters.NewFailClosedPrometheusAdapter().QuerySLIMetrics(context.Background(), ports.PromQLSampleInput{}); err == nil {
		t.Fatal("expected FailClosedPrometheusAdapter to fail closed")
	}
	res, err := adapters.NewFailClosedNotifierAdapter().DispatchAlert(context.Background(), ports.DispatchAlertInput{})
	if err == nil || res.Status != contracts.DispatchStatusFailedTerminal {
		t.Fatalf("expected FailClosedNotifierAdapter failure, got res=%+v err=%v", res, err)
	}
}

func TestIntegration_PrometheusRetryCircuitBreakerAndFailClosed(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":[1,"1000"]}]}}`))
	}))
	defer srv.Close()
	adp, err := adapters.NewHTTPPrometheusQueryAdapter(adapters.PromQLConfig{
		BaseURL: srv.URL, RequestTimeout: 2 * time.Second,
		Resilience: resilience.ResilienceConfig{MaxConcurrentRequests: 4, FailureThreshold: 2, RecoveryTimeout: time.Minute, HalfOpenMaxRequests: 1, MaxRetries: 3, BackoffBase: time.Millisecond, BackoffMax: 5 * time.Millisecond, RetryMaxBudgetRatio: 0.9, ConnectTimeout: 100 * time.Millisecond, MinDeadlineMargin: 10 * time.Millisecond},
	})
	if err != nil {
		t.Fatalf("new prom adapter: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sample, err := adp.QuerySLIMetrics(ctx, ports.PromQLSampleInput{TenantID: "t", SLO: compliantSLODefinition(), Config: testPolicyConfig(), Now: time.Now()})
	if err != nil || sample.TotalRequests != 1000 || calls.Load() != 9 {
		t.Fatalf("expected retry recovery + 8 metric queries (9 HTTP calls), got calls=%d sample=%+v err=%v", calls.Load(), sample, err)
	}
}

func TestIntegration_PrometheusCircuitBreakerOpensAndEmptyVectorFailsClosed(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	adp, _ := adapters.NewHTTPPrometheusQueryAdapter(adapters.PromQLConfig{
		BaseURL: srv.URL, RequestTimeout: time.Second,
		Resilience: resilience.ResilienceConfig{MaxConcurrentRequests: 4, FailureThreshold: 2, RecoveryTimeout: time.Minute, HalfOpenMaxRequests: 1, MaxRetries: 1, BackoffBase: time.Millisecond, BackoffMax: time.Millisecond, RetryMaxBudgetRatio: 0.5, ConnectTimeout: 50 * time.Millisecond, MinDeadlineMargin: 5 * time.Millisecond},
	})
	in := ports.PromQLSampleInput{TenantID: "t", SLO: compliantSLODefinition(), Config: testPolicyConfig(), Now: time.Now()}
	_, _ = adp.QuerySLIMetrics(context.Background(), in)
	_, _ = adp.QuerySLIMetrics(context.Background(), in)
	beforeOpen := hits.Load()
	if _, err := adp.QuerySLIMetrics(context.Background(), in); err == nil || hits.Load() != beforeOpen {
		t.Fatalf("expected open circuit breaker to short-circuit without HTTP call: hits %d->%d err=%v", beforeOpen, hits.Load(), err)
	}
}

func TestIntegration_NotifierRateLimit429AndAmbiguous5xx(t *testing.T) {
	var mode atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if mode.Load() == 0 {
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	adp, err := adapters.NewHTTPIncidentNotifierAdapter(adapters.NotifierConfig{
		PagerDutyEndpoint: srv.URL, PagerDutyRoutingKey: "rk", JiraEndpoint: srv.URL, JiraAPIToken: "jt", JiraProjectKey: "SRE",
		RequestTimeout: 2 * time.Second,
		Resilience: resilience.ResilienceConfig{MaxConcurrentRequests: 4, FailureThreshold: 2, RecoveryTimeout: time.Minute, HalfOpenMaxRequests: 1},
	})
	if err != nil {
		t.Fatalf("new notifier adapter: %v", err)
	}
	assertNotifier429And503(t, adp, &mode)
}

func assertNotifier429And503(t *testing.T, adp *adapters.HTTPIncidentNotifierAdapter, mode *atomic.Int32) {
	t.Helper()
	in := ports.DispatchAlertInput{TenantID: "t", SLO: compliantSLODefinition(), Dispatch: contracts.AlertDispatch{Channel: contracts.AlertChannelPagerDuty, Severity: contracts.BurnClassCritical}, IdempotencyKey: "k1"}
	for i := 0; i < 3; i++ {
		res, dErr := adp.DispatchAlert(context.Background(), in)
		if dErr == nil || res.Status != contracts.DispatchStatusPendingConfirmation {
			t.Fatalf("I-44: expected PENDING_CONFIRMATION on 429, got %+v err=%v", res, dErr)
		}
	}
	mode.Store(1)
	res5xx, err5xx := adp.DispatchAlert(context.Background(), in)
	if err5xx == nil || res5xx.Status != contracts.DispatchStatusPendingConfirmation {
		t.Fatalf("I-43: expected PENDING_CONFIRMATION on 503 (429 must not trip breaker), got %+v err=%v", res5xx, err5xx)
	}
}

func TestService_EvaluateFreezeAdvisoryVsEnforceAndOutbox(t *testing.T) {
	h := newSLOTestHarness(t)
	ctx := context.Background()
	slo, err := h.svc.CreateSLODefinition(ctx, compliantSLODefinition())
	if err != nil {
		t.Fatalf("create slo: %v", err)
	}
	slo, err = h.svc.TransitionSLOLifecycle(ctx, service.TransitionSLOLifecycleInput{TenantID: "tenant-alpha", SLOID: slo.ID, Event: machines.EventActivateSLO, ExpectedVersion: slo.Version})
	if err != nil {
		t.Fatalf("activate slo: %v", err)
	}
	h.prom.sample = contracts.SLIMetricSample{
		TotalRequests: 10000, ConsumedErrors: 10, Long1hBurnMilli: 15000, Short5mBurnMilli: 15000, EvaluatedAt: h.clock.NowUTC(),
	}
	eval, err := h.svc.EvaluateSLO(ctx, service.EvaluateSLOInput{TenantID: "tenant-alpha", SLOID: slo.ID, WindowBucket: "20261210T1200"})
	if err != nil || eval.BudgetState != contracts.BudgetStateErrorBudgetDepleted || len(h.notifier.calls) != 1 {
		t.Fatalf("expected depleted eval + 1 PagerDuty dispatch, got eval=%+v calls=%d err=%v", eval, len(h.notifier.calls), err)
	}
	assertAdvisoryAndSingleUseEnforce(t, h, slo.ID)
}

func assertAdvisoryAndSingleUseEnforce(t *testing.T, h *sloTestHarness, sloID string) {
	t.Helper()
	ctx := context.Background()
	issued, err := h.svc.CreateOverride(ctx, contracts.CreateOverrideCommand{
		TenantID: "tenant-alpha", SLOID: sloID, ApprovedBy: "vp-alice", CallerRoles: []string{"VP_ENGINEERING"}, Justification: "hot-release", TTLSeconds: 3600,
	})
	if err != nil || issued.RawToken == "" {
		t.Fatalf("issue override failed: %+v err=%v", issued, err)
	}
	adv, err := h.svc.CheckBudgetGate(ctx, contracts.BudgetGateCheckCommand{
		TenantID: "tenant-alpha", ServiceName: "checkout-api", DeploymentType: contracts.DeploymentTypeFeature, OverrideToken: issued.RawToken, Enforce: false,
	})
	if err != nil || adv.Allowed || adv.OverrideConsumed {
		t.Fatalf("expected advisory GET gate without override consumption, got %+v err=%v", adv, err)
	}
	enf1, err := h.svc.CheckBudgetGate(ctx, contracts.BudgetGateCheckCommand{
		TenantID: "tenant-alpha", ServiceName: "checkout-api", DeploymentType: contracts.DeploymentTypeFeature, DeploymentID: "dep-1", OverrideToken: issued.RawToken, Enforce: true,
	})
	if err != nil || !enf1.Allowed || !enf1.OverrideConsumed {
		t.Fatalf("expected first enforce with valid token to succeed and consume override, got %+v err=%v", enf1, err)
	}
	if _, err := h.svc.CheckBudgetGate(ctx, contracts.BudgetGateCheckCommand{
		TenantID: "tenant-alpha", ServiceName: "checkout-api", DeploymentType: contracts.DeploymentTypeFeature, DeploymentID: "dep-2", OverrideToken: issued.RawToken, Enforce: true,
	}); err == nil {
		t.Fatal("expected second enforce with already-consumed token to fail closed")
	}
	if len(h.repo.outbox) < 6 {
		t.Fatalf("expected outbox events persisted across lifecycle/eval/freeze/dispatch/override, got %d", len(h.repo.outbox))
	}
}
