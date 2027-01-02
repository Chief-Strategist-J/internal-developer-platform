/*
ALGORITHM & ARCHITECTURE BLUEPRINT: RELIABILITY OVERVIEW POSTGRES TEST (BR-VIEW-01, BR-SVC-01)

 1. Role:
    - Drives saved view storage and the service rollup against real PostgreSQL with RLS.
 2. Invariants:
    - A private view is invisible to other users and tenants; zero samples is UNKNOWN. Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
)

func overviewStore(t *testing.T) *adapters.OperationsPostgresAdapter {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL is not set")
	}
	pool, err := sql.Open("postgres", dsn)
	overviewMust(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	return adapters.NewOperationsPostgresAdapter(pool)
}

func overviewMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestBRVIEW01_PrivateViewStaysWithItsOwnerAndTenant(t *testing.T) {
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	view := contracts.SavedView{ID: uuid.NewString(), OwnerID: "user-1", SavedViewSpec: contracts.SavedViewSpec{
		Name: "weekly", Scope: contracts.ViewScopePrivate, TimeRange: "24h", ServiceIDs: []string{"api"}, PinnedCards: []string{}}}
	overviewMust(t, store.InsertView(ctx, tenant, view))
	got, err := store.GetView(ctx, tenant, "user-1", view.ID)
	overviewMust(t, err)
	if got.Name != view.Name || got.Version != 1 || len(got.ServiceIDs) != 1 {
		t.Fatalf("unexpected view: %+v", got)
	}
	if _, err = store.GetView(ctx, tenant, "user-2", view.ID); err == nil {
		t.Fatal("another user read a private view")
	}
	if _, err = store.GetView(ctx, uuid.NewString(), "user-1", view.ID); err == nil {
		t.Fatal("another tenant read the view")
	}
	if store.DeleteView(ctx, tenant, view.ID, 2) == nil {
		t.Fatal("a stale delete succeeded")
	}
	overviewMust(t, store.DeleteView(ctx, tenant, view.ID, 1))
}

func TestBRSVC01_CheckWithoutSamplesIsUnknown(t *testing.T) {
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	body, err := json.Marshal(contracts.HealthCheckSpec{ServiceName: "api", PeriodSeconds: 30, FailureThreshold: 3, DegradedLatencyMs: 100})
	overviewMust(t, err)
	check := contracts.Resource{ID: uuid.NewString(), TenantID: tenant, Kind: contracts.KindHealthCheck, Body: body, Status: []byte(`{"consecutiveFailures":0}`)}
	overviewMust(t, store.Insert(ctx, check, nil))
	state := func() string {
		samples, err := store.ServiceSamples(ctx, tenant, time.Now().Add(-time.Minute))
		overviewMust(t, err)
		if len(samples) != 1 {
			t.Fatalf("want one service, got %+v", samples)
		}
		return rules.ClassifyService(samples[0], samples[0].DegradedLatencyMs, time.Now()).State
	}
	if got := state(); got != contracts.ServiceUnknown {
		t.Fatalf("no samples: got %s", got)
	}
	result := contracts.CheckResult{ID: uuid.NewString(), CheckedAt: time.Now(), Success: true, DurationSeconds: 0.5}
	overviewMust(t, store.AddResult(ctx, tenant, check.ID, result, time.Now().Add(-time.Hour)))
	if got := state(); got != contracts.ServiceDegraded {
		t.Fatalf("slow sample: got %s", got)
	}
}

func TestBRUPT01_RollupCountsRawResultsAndSettingsDefaultToNull(t *testing.T) {
	store, ctx, tenant := overviewStore(t), context.Background(), uuid.NewString()
	body, err := json.Marshal(contracts.HealthCheckSpec{ServiceName: "api", PeriodSeconds: 60, FailureThreshold: 3})
	overviewMust(t, err)
	check := contracts.Resource{ID: uuid.NewString(), TenantID: tenant, Kind: contracts.KindHealthCheck, Body: body, Status: []byte(`{}`)}
	overviewMust(t, store.Insert(ctx, check, nil))
	now := time.Now().UTC()
	failed := contracts.CheckResult{ID: uuid.NewString(), CheckedAt: now, DurationSeconds: 0.1}
	overviewMust(t, store.AddResult(ctx, tenant, check.ID, failed, now.Add(-time.Hour)))
	overviewMust(t, store.RollupUptime(ctx, now.Add(-time.Hour), nil))
	rows, err := store.Uptime(ctx, tenant, now.Add(-48*time.Hour))
	overviewMust(t, err)
	window := rules.UptimeWindow{From: now.Truncate(24 * time.Hour), Days: 1, DownSeconds: 60}
	services, down := rules.Uptime(rows, window)
	if down != 1 || len(services) != 1 || services[0].Days[0].Status != contracts.DayDown || *services[0].UptimePercent != 0 {
		t.Fatalf("unexpected bars: %+v", services)
	}
	settings, err := store.Settings(ctx, tenant)
	overviewMust(t, err)
	if settings.SlowRatioPercent != nil {
		t.Fatalf("unset settings must stay null: %+v", settings)
	}
}
