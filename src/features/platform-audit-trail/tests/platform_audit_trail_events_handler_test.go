package tests

import (
	"context"
	"testing"
	"time"

	eventsv1 "internal-developer-platform/src/features/platform-audit-trail/internal/api/events/v1"
	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/platform-audit-trail/internal/service"
)

func patInbound(id string, at time.Time) contracts.InboundEvent {
	return contracts.InboundEvent{
		SpecVersion: "1.0", ID: id, Source: "secrets-management", Type: "secrets-management.audit.secret_created.v1",
		Subject: "secret/" + id, TenantID: "tenant-events", Time: at,
	}
}

func TestEventsHandler_DuplicateAndOutOfOrderDelivery(t *testing.T) {
	pool := patOpenDB(t)
	b := patPostgresBackend(pool)
	pg := adapters.NewPostgresAdapter(pool, patRequestTimeout)
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime()).WithInbox(pg)
	handler := eventsv1.NewAuditEventsHandler(svc)
	now := time.Now().UTC()
	tenant := patUnique("tenant-events")
	newer, older := patInbound(patUnique("a1b2c3"), now), patInbound(patUnique("d4e5f6"), now.Add(-time.Hour))
	newer.TenantID, older.TenantID = tenant, tenant
	for _, in := range []contracts.InboundEvent{newer, older, newer, older} {
		if err := handler.Handle(context.Background(), in); err != nil {
			t.Fatalf("handle: %v", err)
		}
	}
	pending := patPending(t, b, tenant)
	if len(pending) != 2 {
		t.Fatalf("want 2 audit rows, got %d", len(pending))
	}
}

func TestEventsHandler_RefusalsAreNotRecordedAsSuccess(t *testing.T) {
	for verb, want := range map[string]string{"secret_access_denied": "denied", "webhook_rejected": "denied", "secret_created": "success"} {
		in := patInbound("a1", time.Now())
		in.Type = "secrets-management.audit." + verb + ".v1"
		ev, err := contracts.AuditEventFromInbound(in)
		if err != nil || ev.Data.Outcome.Status != want {
			t.Errorf("%s: want %s, got %q (%v)", verb, want, ev.Data.Outcome.Status, err)
		}
	}
}

func TestAuditEventFromInbound_CarriesPayload(t *testing.T) {
	in := patInbound("evt-data", time.Now())
	in.Data = []byte(`{"actor":"user-7","outcome":"failure","path":"team/db"}`)
	ev, err := contracts.AuditEventFromInbound(in)
	if err != nil {
		t.Fatalf("map inbound: %v", err)
	}
	if ev.Data.Actor.SubjectID != "user-7" || ev.Data.Outcome.Status != contracts.OutcomeFailure || ev.Data.After["path"] != "team/db" {
		t.Errorf("payload lost: %+v", ev.Data)
	}
	in.Data = []byte(`{"actorId":"user-9"}`)
	if ev, err = contracts.AuditEventFromInbound(in); err != nil || ev.Data.Actor.SubjectID != "user-9" {
		t.Errorf("actorId lost: %+v %v", ev.Data, err)
	}
	in.Data = []byte(`[1]`)
	if _, err := contracts.AuditEventFromInbound(in); err == nil {
		t.Error("non-object data must be rejected")
	}
}
