/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SCREEN TESTS (BR-AUD-01..06)

 1. Role:
    - Categories, sensitivity, before/after redaction, filters, counts, cursor end and retention on real Postgres.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
	"internal-developer-platform/src/features/platform-audit-trail/internal/service"
)

func patPlainEvent(t *testing.T, tenant string) contracts.AuditEvent {
	t.Helper()
	ev := patValidEvent(t, tenant)
	ev.Source = "source-control-integration"
	ev.Data.Action.Verb = "update"
	return ev
}

func patScreen(t *testing.T, events ...contracts.AuditEvent) *service.AuditService {
	t.Helper()
	b := patDBBackend(t)
	svc := patService(b).WithRetention(b.store.(ports.RetentionPort))
	for _, ev := range events {
		if err := patRecord(t, svc, b, ev); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.RelayPending(context.Background(), contracts.DefaultRelayBatchSize); err != nil {
		t.Fatal(err)
	}
	return svc
}

func patList(t *testing.T, svc *service.AuditService, q contracts.ListQuery) []contracts.AuditEvent {
	t.Helper()
	q.Limit = contracts.DefaultRelayBatchSize
	got, err := svc.List(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestBRAUD_CrossTenantReadSeesNothing(t *testing.T) {
	a, b := patUnique("tenant-a"), patUnique("tenant-b")
	svc := patScreen(t, patPlainEvent(t, a))
	if got := patList(t, svc, contracts.ListQuery{TenantID: b}); len(got) != 0 {
		t.Fatalf("foreign events: %v", got)
	}
	counts, err := svc.Summarize(context.Background(), b, false)
	if err != nil || counts.Total != 0 || len(counts.Categories) != 0 {
		t.Fatalf("foreign counts: %+v %v", counts, err)
	}
}

func TestBRAUD_SecretsInBeforeAndAfterAreRedacted(t *testing.T) {
	tenant := patUnique("tenant-redact")
	ev := patPlainEvent(t, tenant)
	ev.Data.Before = map[string]any{"password": "old-plain-value"}
	ev.Data.After = map[string]any{"role": "Member", "apiKey": "new-plain-value"}
	got := patList(t, patScreen(t, ev), contracts.ListQuery{TenantID: tenant})
	if len(got) != 1 || !got[0].Redacted || got[0].Data.After["role"] != "Member" {
		t.Fatalf("unexpected: %+v", got)
	}
	for _, v := range []any{got[0].Data.Before["password"], got[0].Data.After["apiKey"]} {
		if s, _ := v.(string); !strings.HasPrefix(s, "[REDACTED_PII") {
			t.Fatalf("secret stored: %v", v)
		}
	}
}

func TestBRAUD_EmptyCategoryAndNoDiffStayListedOnlyUnderAll(t *testing.T) {
	tenant := patUnique("tenant-uncategorised")
	ev := patPlainEvent(t, tenant)
	ev.Source = "unlisted-source"
	svc := patScreen(t, ev)
	all := patList(t, svc, contracts.ListQuery{TenantID: tenant})
	if len(all) != 1 || all[0].Data.Category != "" || all[0].Data.Before != nil || all[0].Data.After != nil {
		t.Fatalf("unexpected: %+v", all)
	}
	for _, category := range contracts.Categories {
		if got := patList(t, svc, contracts.ListQuery{TenantID: tenant, Category: category}); len(got) != 0 {
			t.Fatalf("%s holds an uncategorised event", category)
		}
	}
	counts, err := svc.Summarize(context.Background(), tenant, false)
	if err != nil || counts.Total != 1 || len(counts.Categories) != 0 {
		t.Fatalf("counts: %+v %v", counts, err)
	}
}

func TestBRAUD_SensitiveHiddenFromListAndCounts(t *testing.T) {
	tenant := patUnique("tenant-sensitive")
	svc := patScreen(t, patPlainEvent(t, tenant), patValidEvent(t, tenant))
	if got := patList(t, svc, contracts.ListQuery{TenantID: tenant, HideSensitive: true}); len(got) != 1 || got[0].Data.Sensitive {
		t.Fatalf("hidden list: %+v", got)
	}
	if got := patList(t, svc, contracts.ListQuery{TenantID: tenant, SensitiveOnly: true}); len(got) != 1 || !got[0].Data.Sensitive {
		t.Fatalf("sensitive list: %+v", got)
	}
	counts, err := svc.Summarize(context.Background(), tenant, true)
	if err != nil || counts.Total != 1 || counts.Sensitive != 0 {
		t.Fatalf("hidden counts: %+v %v", counts, err)
	}
}

func TestBRAUD_CursorAtTheEndIsAnEmptyPage(t *testing.T) {
	tenant := patUnique("tenant-end")
	ev := patPlainEvent(t, tenant)
	svc := patScreen(t, ev)
	for _, desc := range []bool{false, true} {
		if got := patList(t, svc, contracts.ListQuery{TenantID: tenant, AfterID: ev.ID, Descending: desc}); len(got) != 0 {
			t.Fatalf("desc=%v: %v", desc, got)
		}
	}
}

func TestBRAUD_RetentionStartsUnsetAndRejectsStaleWrites(t *testing.T) {
	ctx := context.Background()
	tenant := patUnique("tenant-retention")
	svc := patScreen(t)
	unset, err := svc.Retention(ctx, tenant)
	if err != nil || unset.Version != 0 || unset.Days != 0 {
		t.Fatalf("no default may exist: %+v %v", unset, err)
	}
	next := contracts.RetentionSetting{TenantID: tenant, Days: 30}
	if err = svc.SetRetention(ctx, "user-1", unset, next); err != nil {
		t.Fatal(err)
	}
	if err = svc.SetRetention(ctx, "user-1", unset, next); !errors.Is(err, contracts.ErrRetentionStale) {
		t.Fatalf("stale write: %v", err)
	}
	if other, _ := svc.Retention(ctx, patUnique("tenant-other")); other.Version != 0 {
		t.Fatalf("retention crossed tenants: %+v", other)
	}
}

func TestBRAUD07_ExportIsFilteredAndItselfAudited(t *testing.T) {
	ctx := context.Background()
	tenant := patUnique("tenant-export")
	svc := patScreen(t, patPlainEvent(t, tenant), patValidEvent(t, tenant))
	q := contracts.ListQuery{TenantID: tenant, HideSensitive: true, Limit: contracts.DefaultRelayBatchSize}
	got, err := svc.Export(ctx, "user-1", q, contracts.FormatCSV)
	if err != nil || len(got) != 1 || got[0].Data.Sensitive {
		t.Fatalf("export: %+v %v", got, err)
	}
	if _, err = svc.RelayPending(ctx, contracts.DefaultRelayBatchSize); err != nil {
		t.Fatal(err)
	}
	for _, ev := range patList(t, svc, contracts.ListQuery{TenantID: tenant, SensitiveOnly: true}) {
		if ev.Data.Action.Verb == contracts.VerbExported && ev.Data.Actor.SubjectID == "user-1" {
			return
		}
	}
	t.Fatal("the export was not audited")
}
