/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT LEASE BOUNDS TESTS (M-157, M-158, I-150)

 1. Role:
    - Startup inequalities, tick overrun without double paging, and fencing of a worker that lost its lease.
 2. Invariants:
    - Clock, ids and pager are fakes; no sleeps (TS-07). Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/service"
)

type imtSlowPager struct {
	clock *imtClock
	step  time.Duration
	keys  []string
	onNth map[int]func()
}

func (p *imtSlowPager) Page(_ context.Context, _ contracts.Target, page contracts.Page) error {
	p.keys = append(p.keys, page.DedupKey)
	if hook := p.onNth[len(p.keys)]; hook != nil {
		hook()
	}
	p.clock.now = p.clock.now.Add(p.step)
	return nil
}

func imtLeaseFixture(t *testing.T, lease, pagerTimeout, step time.Duration) (*service.IncidentService, *sql.DB, string, *imtClock, *imtSlowPager) {
	t.Helper()
	db, tenant := imtOpenDB(t), imtUniqueTenant()
	repo, clock := adapters.NewPostgresAdapter(db), &imtClock{now: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)}
	pager := &imtSlowPager{clock: clock, step: step, onNth: map[int]func(){}}
	svc := service.NewIncidentService(service.Deps{
		Repo: repo, Pager: pager, Runtime: contracts.Runtime{IDs: &imtIDs{}, Clock: clock},
		Config: contracts.Config{
			WebhookTokens: tenant + ":" + imtToken, PagerTargets: tenant + ":primary:pagerduty:p," + tenant + ":secondary:pagerduty:s",
			PageLease: lease, PagerTimeout: pagerTimeout, WorkerBatch: 1000,
		},
	})
	return svc, db, tenant, clock, pager
}

func imtOpen(t *testing.T, svc *service.IncidentService, tenant string, services ...string) {
	t.Helper()
	for _, name := range services {
		raw, err := json.Marshal(contracts.Webhook{Version: contracts.WebhookVersion, Alerts: []contracts.Alert{{
			Status: contracts.AlertFiring, Fingerprint: name,
			Labels: map[string]string{"alertname": name, "service": name, "cluster": "c1", "environment": "prod", "severity": "high"},
		}}})
		imtMust(t, err)
		imtMust(t, svc.Receive(context.Background(), tenant, raw))
	}
	imtMust(t, svc.ProcessInbox(context.Background()))
}

func TestM158_LeaseShorterThanOneIncidentIsRefusedAtStartup(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	budget := cfg.ItemBudget()
	if want := time.Duration(cfg.MaxTierTargets()) * cfg.PagerTimeout; budget != want || budget == 0 {
		t.Fatalf("budget %s must be targets x pager timeout", budget)
	}
	short := cfg
	short.PageLease = budget - time.Nanosecond
	if err := short.Validate(); err == nil || !strings.Contains(err.Error(), "page_lease") {
		t.Fatalf("a lease shorter than one incident must fail fast, got %v", err)
	}
	exact := cfg
	exact.PageLease = budget
	if err := exact.Validate(); err != nil {
		t.Fatalf("a lease equal to one incident is valid: %v", err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("defaults must be valid: %v", err)
	}
}

func TestM157_ShutdownShorterThanOneIncidentIsRefusedAtStartup(t *testing.T) {
	cfg := contracts.Config{}.WithDefaults()
	cfg.ShutdownDeadline = cfg.ItemBudget() - time.Nanosecond
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "shutdown") {
		t.Fatalf("got %v", err)
	}
	cfg.ShutdownDeadline = cfg.ItemBudget()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestM158_OverrunningTickNeverPagesAnIncidentTwice(t *testing.T) {
	svc, _, tenant, clock, pager := imtLeaseFixture(t, 12*time.Second, 5*time.Second, 5*time.Second)
	imtOpen(t, svc, tenant, "svc-a", "svc-b", "svc-c", "svc-d")
	_ = svc.Escalate(context.Background())
	first := len(pager.keys)
	if first == 0 || first >= 4 {
		t.Fatalf("the tick must stop before the lease can lapse, paged %d of 4", first)
	}
	_ = svc.Escalate(context.Background())
	if len(pager.keys) != first {
		t.Fatalf("a second worker inside the lease must not re-page, %d then %d", first, len(pager.keys))
	}
	for round := 0; round < 4; round++ {
		clock.now = clock.now.Add(13 * time.Second)
		_ = svc.Escalate(context.Background())
	}
	seen := map[string]bool{}
	for _, key := range pager.keys {
		if seen[key] {
			t.Fatalf("dedup key %s paged twice", key)
		}
		seen[key] = true
	}
	if len(seen) < 4 {
		t.Fatalf("every incident is paged once after lease expiry, got %d", len(seen))
	}
}

func TestI150_WorkerThatLostItsLeaseCannotRecordAStep(t *testing.T) {
	svc, db, tenant, clock, pager := imtLeaseFixture(t, 12*time.Second, 5*time.Second, time.Second)
	imtOpen(t, svc, tenant, "svc-a")
	pager.onNth[1] = func() {
		clock.now = clock.now.Add(13 * time.Second)
		pager.onNth[2] = nil
		_ = svc.Escalate(context.Background())
	}
	_ = svc.Escalate(context.Background())
	all, err := svc.List(context.Background(), contracts.ListQuery{TenantID: tenant})
	imtMust(t, err)
	if len(all) != 1 {
		t.Fatalf("one incident expected, got %d", len(all))
	}
	if all[0].Tier != 1 {
		t.Fatalf("only the worker holding the lease advances the tier, got tier %d", all[0].Tier)
	}
	if n := imtTimeline(t, db, tenant, all[0].ID, contracts.EntryPage); n != 1 {
		t.Fatalf("the stale worker must not append a second page entry, got %d", n)
	}
	if len(pager.keys) < 2 || pager.keys[0] != pager.keys[1] {
		t.Fatalf("a re-page after lease loss reuses the dedup key so the provider collapses it: %v", pager.keys)
	}
}
