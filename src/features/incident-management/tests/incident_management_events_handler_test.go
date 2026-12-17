/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT DELIVERY AND ESCALATION TESTS (P0-01, P0-02, I-52)

 1. Role:
    - Dedup, duplicate and out-of-order delivery, escalation tiers, retries, acknowledge and resolve on the Postgres adapter.
 2. Invariants:
    - Clock, ids and pager are fakes; no sleeps (TS-07). Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/incident-management/internal/service"
)

const imtToken = "0123456789abcdef0123456789abcdef"

type imtClock struct{ now time.Time }

func (c *imtClock) Now() time.Time { return c.now }

type imtIDs struct{ n int }

func (i *imtIDs) NewID() (string, error) {
	i.n++
	return "id-" + strconv.Itoa(1000+i.n), nil
}

type imtPager struct {
	pages []contracts.Page
	keys  []string
	err   error
}

func (p *imtPager) Page(_ context.Context, target contracts.Target, page contracts.Page) error {
	p.pages = append(p.pages, page)
	p.keys = append(p.keys, target.Key)
	return p.err
}

type imtFixture struct {
	t      *testing.T
	svc    *service.IncidentService
	repo   *adapters.PostgresAdapter
	db     *sql.DB
	tenant string
	pager  *imtPager
	clock  *imtClock
}

func imtUniqueTenant() string { return "t-" + strconv.FormatInt(time.Now().UnixNano(), 36) }

func imtTimeline(t *testing.T, db *sql.DB, tenant, incidentID, kind string) int {
	t.Helper()
	var n int
	imtMust(t, db.QueryRow("SELECT count(*) FROM incident_management.incident_timeline WHERE tenant_id = $1 AND incident_id = $2 AND kind = $3", tenant, incidentID, kind).Scan(&n))
	return n
}

func imtNewFixture(t *testing.T) imtFixture {
	db := imtOpenDB(t)
	f := imtFixture{t: t, db: db, repo: adapters.NewPostgresAdapter(db), tenant: imtUniqueTenant(), pager: &imtPager{}, clock: &imtClock{now: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)}}
	f.svc = service.NewIncidentService(service.Deps{
		Repo: f.repo, Pager: f.pager, Runtime: contracts.Runtime{IDs: &imtIDs{}, Clock: f.clock},
		Config: contracts.Config{
			WebhookTokens: f.tenant + ":" + imtToken,
			WorkerBatch:   1000,
			PagerTargets:  f.tenant + ":primary:pagerduty:p," + f.tenant + ":secondary:pagerduty:s," + f.tenant + ":engineering_manager:opsgenie:m",
		},
	})
	return f
}

func imtMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func imtBody(t *testing.T, status, alertname, severity string) []byte {
	t.Helper()
	raw, err := json.Marshal(contracts.Webhook{Version: contracts.WebhookVersion, Alerts: []contracts.Alert{{
		Status: status, Fingerprint: alertname,
		Labels: map[string]string{"alertname": alertname, "service": "checkout", "cluster": "c1", "environment": "prod", "severity": severity},
	}}})
	imtMust(t, err)
	return raw
}

func (f imtFixture) deliver(status, alertname, severity string) {
	f.t.Helper()
	imtMust(f.t, f.svc.Receive(context.Background(), f.tenant, imtBody(f.t, status, alertname, severity)))
	imtMust(f.t, f.svc.ProcessInbox(context.Background()))
}

func (f imtFixture) escalateAfter(d time.Duration) {
	f.t.Helper()
	f.clock.now = f.clock.now.Add(d)
	_ = f.svc.Escalate(context.Background())
}

func (f imtFixture) incidents() []contracts.Incident {
	f.t.Helper()
	out, err := f.svc.List(context.Background(), contracts.ListQuery{TenantID: f.tenant})
	imtMust(f.t, err)
	return out
}

func (f imtFixture) only() contracts.Incident {
	f.t.Helper()
	all := f.incidents()
	if len(all) != 1 {
		f.t.Fatalf("expected one incident, got %d", len(all))
	}
	return all[0]
}

func imtCommand(inc contracts.Incident) contracts.Command {
	return contracts.Command{TenantID: inc.TenantID, Actor: "user-1", IncidentID: inc.ID, ExpectedVersion: inc.Version}
}

func TestP001_AlertStormMakesOneIncidentAndNoDuplicatePages(t *testing.T) {
	f := imtNewFixture(t)
	for _, name := range []string{"IOPS", "Latency", "Restarts", "IOPS"} {
		f.deliver(contracts.AlertFiring, name, "critical")
		f.escalateAfter(time.Second)
	}
	f.only()
	if len(f.pager.pages) != 2 {
		t.Fatalf("sev1 pages primary and secondary once, got %d", len(f.pager.pages))
	}
}

func TestP001_NewAlertAfterTheWindowOpensANewIncidentButARepeatDoesNot(t *testing.T) {
	f := imtNewFixture(t)
	f.deliver(contracts.AlertFiring, "IOPS", "critical")
	f.clock.now = f.clock.now.Add(time.Hour)
	f.deliver(contracts.AlertFiring, "IOPS", "critical")
	f.only()
	f.clock.now = f.clock.now.Add(time.Hour)
	f.deliver(contracts.AlertFiring, "Latency", "critical")
	if got := len(f.incidents()); got != 2 {
		t.Fatalf("expected a second incident after the window, got %d", got)
	}
}

func TestI52_ResolvedBeforeFiringAndSeverityUpgrade(t *testing.T) {
	f := imtNewFixture(t)
	f.deliver(contracts.AlertResolved, "IOPS", "critical")
	if len(f.incidents()) != 0 {
		t.Fatal("a resolved alert must not open an incident")
	}
	f.deliver(contracts.AlertFiring, "IOPS", "warning")
	f.escalateAfter(time.Second)
	if len(f.pager.pages) != 0 {
		t.Fatal("sev3 must not page")
	}
	f.deliver(contracts.AlertFiring, "Latency", "critical")
	f.escalateAfter(time.Second)
	if f.only().Severity != contracts.Sev1 || len(f.pager.pages) != 2 {
		t.Fatalf("upgrade must page as sev1, pages=%d", len(f.pager.pages))
	}
}

func TestEC01_UnacknowledgedPageEscalatesThenStops(t *testing.T) {
	f := imtNewFixture(t)
	f.deliver(contracts.AlertFiring, "IOPS", "critical")
	f.escalateAfter(time.Second)
	f.escalateAfter(time.Minute)
	if len(f.pager.pages) != 2 || f.only().State != contracts.StatePaged {
		t.Fatalf("no escalation before the deadline, pages=%d", len(f.pager.pages))
	}
	f.escalateAfter(5 * time.Minute)
	f.escalateAfter(5 * time.Minute)
	f.escalateAfter(5 * time.Minute)
	inc := f.only()
	if len(f.pager.pages) != 4 || f.pager.keys[3] != "m" || inc.NextEscalationAt != nil {
		t.Fatalf("expected secondary and manager once, keys=%v", f.pager.keys)
	}
	if imtTimeline(t, f.db, f.tenant, inc.ID, contracts.EntryExhausted) != 1 {
		t.Fatal("exhaustion must be recorded")
	}
}

func TestI05_PagerFailureRetriesWithTheSameDedupKey(t *testing.T) {
	f := imtNewFixture(t)
	f.pager.err = contracts.ErrPagerFailed
	f.deliver(contracts.AlertFiring, "IOPS", "high")
	f.escalateAfter(time.Second)
	f.escalateAfter(time.Minute)
	f.escalateAfter(time.Minute)
	if len(f.pager.pages) != 3 || f.pager.pages[0].DedupKey != f.pager.pages[2].DedupKey {
		t.Fatalf("expected three attempts with one key, got %d", len(f.pager.pages))
	}
	f.escalateAfter(time.Second)
	if f.pager.keys[3] != "s" || f.only().State != contracts.StateDeclared {
		t.Fatalf("exhausted retries must move to the next tier, keys=%v", f.pager.keys)
	}
}

func TestP002_AcknowledgeStopsPagingAndResolveRecordsPostMortem(t *testing.T) {
	f := imtNewFixture(t)
	f.deliver(contracts.AlertFiring, "IOPS", "critical")
	f.escalateAfter(time.Second)
	stale := imtCommand(f.only())
	stale.ExpectedVersion--
	if _, err := f.svc.Acknowledge(context.Background(), stale); err == nil {
		t.Fatal("stale version must be refused")
	}
	acked, err := f.svc.Acknowledge(context.Background(), imtCommand(f.only()))
	imtMust(t, err)
	f.escalateAfter(time.Hour)
	if len(f.pager.pages) != 2 || acked.AcknowledgedBy != "user-1" {
		t.Fatalf("acknowledged incidents are not paged, pages=%d", len(f.pager.pages))
	}
	done, err := f.svc.Resolve(context.Background(), imtCommand(acked))
	imtMust(t, err)
	if done.PostMortemReviewDueAt.Sub(*done.ResolvedAt) != 72*time.Hour || done.PostMortemActionsDueAt.Sub(*done.ResolvedAt) != 168*time.Hour {
		t.Fatalf("post-mortem due dates wrong: %+v", done)
	}
	if _, err := f.svc.Resolve(context.Background(), imtCommand(done)); err == nil {
		t.Fatal("resolved is terminal")
	}
}

func TestI51_WebhookCredential(t *testing.T) {
	f := imtNewFixture(t)
	tenant, err := f.svc.Authenticate(imtToken)
	if err != nil || tenant != f.tenant {
		t.Fatalf("valid token refused: %v", err)
	}
	for _, bad := range []string{"", imtToken + "x", f.tenant} {
		if _, err := f.svc.Authenticate(bad); !errors.Is(err, contracts.ErrUnauthenticated) {
			t.Errorf("accepted %q", bad)
		}
	}
}
