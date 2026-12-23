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
	slomanagement "internal-developer-platform/src/features/slo-management"
	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"

	"sync/atomic"
	"testing"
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
