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
	mem := adapters.NewMemoryAdapter()
	svc := service.NewAuditService(mem, mem, mem, rules.NewRedactor(nil), contracts.DefaultRuntime()).WithInbox(mem)
	handler := eventsv1.NewAuditEventsHandler(svc)
	now := time.Now().UTC()
	newer, older := patInbound("a1b2c3", now), patInbound("d4e5f6", now.Add(-time.Hour))
	for _, in := range []contracts.InboundEvent{newer, older, newer, older} {
		if err := handler.Handle(context.Background(), in); err != nil {
			t.Fatalf("handle: %v", err)
		}
	}
	pending, err := mem.ClaimPending(context.Background(), 10)
	if err != nil || len(pending) != 2 {
		t.Fatalf("want 2 audit rows, got %d (%v)", len(pending), err)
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
