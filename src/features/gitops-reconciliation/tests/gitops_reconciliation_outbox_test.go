package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/service"
)

func TestGitOpsReconciliationOutboxEventEmission(t *testing.T) {
	ctx := context.Background()
	db := openDatabase(t)
	store := adapters.NewPostgresGitOpsRepositoryAdapter(db)
	argoClient := newHTTPArgoAdapter(t)
	outbox := adapters.NewPostgresOutboxAdapter(db)
	tenant := unique("tenant-outbox")
	recID := unique("rec-outbox")

	svc := service.NewGitOpsReconciliationService(store, argoClient)
	svc.SetOutboxPort(outbox)

	cmd := contracts.SyncCommand{
		ID:                 recID,
		TenantID:           tenant,
		ServiceID:          "svc-outbox",
		AppName:            "outbox-app",
		TargetRevision:     "v1.0.0",
		ProjectEnforcesSig: true,
		CommitSigned:       true,
		AllowedSigningKey:  true,
		RoleReviewed:       true,
		InAllowWindow:      true,
		IdempotencyKey:     unique("idem-outbox"),
	}

	res, err := svc.TriggerReconciliation(ctx, cmd)
	if err != nil {
		t.Fatalf("unexpected error on sync: %v", err)
	}
	if res.Reconciliation.SyncPhase != contracts.SyncPhaseSynced {
		t.Fatalf("expected SYNCED, got %s", res.Reconciliation.SyncPhase)
	}
	pending := ownedOutboxEvents(t, outbox, tenant)
	if len(pending) != 1 {
		t.Fatalf("expected 1 outbox event, got %d", len(pending))
	}
	if pending[0].EventType != contracts.OutboxEventReconciliationSucceeded {
		t.Errorf("expected ReconciliationSucceeded, got %s", pending[0].EventType)
	}
	if pending[0].AggregateID != recID {
		t.Errorf("expected aggregateId %s, got %s", recID, pending[0].AggregateID)
	}

	relayedCount := 0
	_, err = svc.RelayPendingOutboxEvents(ctx, outboxRelayLimit, func(ctx context.Context, ev contracts.OutboxEvent) error {
		if ev.TenantID == tenant {
			relayedCount++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error relaying outbox events: %v", err)
	}
	if relayedCount != 1 {
		t.Fatalf("expected 1 relayed event, got callback %d", relayedCount)
	}

	if remaining := ownedOutboxEvents(t, outbox, tenant); len(remaining) != 0 {
		t.Fatalf("expected 0 remaining unpublished events, got %d", len(remaining))
	}
}

const outboxRelayLimit = 1000

func ownedOutboxEvents(t *testing.T, outbox *adapters.PostgresOutboxAdapter, tenant string) []contracts.OutboxEvent {
	t.Helper()
	all, err := outbox.FetchUnpublished(context.Background(), outboxRelayLimit)
	if err != nil {
		t.Fatalf("unexpected error fetching unpublished: %v", err)
	}
	owned := make([]contracts.OutboxEvent, 0)
	for _, ev := range all {
		if ev.TenantID == tenant {
			owned = append(owned, ev)
		}
	}
	return owned
}

func TestBreakGlassAutoSyncGuard(t *testing.T) {
	ctx := context.Background()
	store := adapters.NewPostgresGitOpsRepositoryAdapter(openDatabase(t))
	argoClient := newHTTPArgoAdapter(t)
	svc := service.NewGitOpsReconciliationService(store, argoClient)

	cmd := contracts.SyncCommand{
		ID:                          unique("rec-bg"),
		TenantID:                    unique("tenant-bg"),
		ServiceID:                   "svc-bg",
		AppName:                     "bg-app",
		TargetRevision:              "v1.0.0",
		ProjectEnforcesSig:          true,
		CommitSigned:                true,
		AllowedSigningKey:           true,
		RoleReviewed:                true,
		InAllowWindow:               true,
		EmergencyChangePending:      true,
		EmergencyCommittedAndSigned: false,
		IdempotencyKey:              unique("idem-bg"),
	}

	_, err := svc.TriggerReconciliation(ctx, cmd)
	if err == nil {
		t.Fatal("expected break-glass guard to block sync when emergency change is uncommitted")
	}
}

func TestOutboxRelayMultiSpanTracing(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(context.Background())
	}()

	ctx := context.Background()
	db := openDatabase(t)
	store := adapters.NewPostgresGitOpsRepositoryAdapter(db)
	argoClient := newHTTPArgoAdapter(t)
	outbox := adapters.NewPostgresOutboxAdapter(db)
	tenant := unique("tenant-trace")
	okID := unique("evt-trace")
	errID := unique("evt-trace-err")
	svc := service.NewGitOpsReconciliationService(store, argoClient)
	svc.SetOutboxPort(outbox)

	if err := outbox.Enqueue(ctx, contracts.OutboxEvent{
		ID:          okID,
		TenantID:    tenant,
		AggregateID: "rec-trace-01",
		EventType:   contracts.OutboxEventReconciliationSucceeded,
		AppName:     "trace-app",
		Revision:    "v1.2.3",
		OccurredAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("unexpected enqueue error: %v", err)
	}
	exporter.Reset()

	seen := 0
	_, err := svc.RelayPendingOutboxEvents(ctx, outboxRelayLimit, func(ctx context.Context, ev contracts.OutboxEvent) error {
		if ev.ID == okID {
			seen++
		}
		return nil
	})
	if err != nil || seen != 1 {
		t.Fatalf("expected 1 relayed event, got %d (err=%v)", seen, err)
	}

	spans := exporter.GetSpans()
	expected := map[string]bool{
		"gitops.reconciliation.outbox_relay":               false,
		"gitops.reconciliation.outbox_relay.fetch":         false,
		"gitops.outbox.postgres.fetch_unpublished":         false,
		"gitops.reconciliation.outbox_relay.process_event": false,
		"gitops.reconciliation.outbox_relay.publish":       false,
		"gitops.outbox.postgres.mark_published":            false,
	}
	parentByName := make(map[string]string, len(spans))
	idToName := make(map[string]string, len(spans))
	for _, s := range spans {
		idToName[s.SpanContext.SpanID().String()] = s.Name
		if _, ok := expected[s.Name]; ok {
			expected[s.Name] = true
		}
		if s.Parent.IsValid() {
			parentByName[s.Name] = s.Parent.SpanID().String()
		}
	}
	for name, seen := range expected {
		if !seen {
			t.Errorf("expected span %s to be emitted", name)
		}
	}
	if idToName[parentByName["gitops.reconciliation.outbox_relay.publish"]] != "gitops.reconciliation.outbox_relay.process_event" {
		t.Errorf("expected publish span parent to be process_event")
	}

	exporter.Reset()
	if err := outbox.Enqueue(ctx, contracts.OutboxEvent{
		ID:          errID,
		TenantID:    tenant,
		AggregateID: "rec-trace-02",
		EventType:   contracts.OutboxEventReconciliationFailed,
		AppName:     "trace-app",
		Revision:    "v1.2.4",
		OccurredAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatalf("unexpected enqueue error: %v", err)
	}
	exporter.Reset()

	_, relayErr := svc.RelayPendingOutboxEvents(ctx, outboxRelayLimit, func(ctx context.Context, ev contracts.OutboxEvent) error {
		if ev.ID != errID {
			return nil
		}
		return errors.New("broker unavailable")
	})
	if relayErr == nil {
		t.Fatal("expected publish error to be returned")
	}

	errSpans := exporter.GetSpans()
	errorMarked := map[string]bool{
		"gitops.reconciliation.outbox_relay":               false,
		"gitops.reconciliation.outbox_relay.process_event": false,
		"gitops.reconciliation.outbox_relay.publish":       false,
	}
	for _, s := range errSpans {
		if _, tracked := errorMarked[s.Name]; tracked && s.Status.Code == codes.Error {
			errorMarked[s.Name] = true
		}
	}
	for name, ok := range errorMarked {
		if !ok {
			t.Errorf("expected span %s to be marked with codes.Error", name)
		}
	}

	if _, nilPubErr := svc.RelayPendingOutboxEvents(ctx, outboxRelayLimit, nil); nilPubErr == nil {
		t.Fatal("expected error when relay publisher is nil")
	}
}
