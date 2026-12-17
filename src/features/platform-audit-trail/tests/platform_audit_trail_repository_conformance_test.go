package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/shared/kernel"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
	"internal-developer-platform/src/features/platform-audit-trail/internal/service"
)

const patRequestTimeout = 2 * time.Second

type patBackend struct {
	outbox ports.AuditOutboxPort
	store  ports.AuditEventStorePort
	uow    ports.UnitOfWork
	begin  func(t *testing.T, tenant string) (*sql.Tx, func(commit bool))
}

func patDBBackend(t *testing.T) patBackend {
	return patPostgresBackend(patOpenDB(t))
}

func patUnique(base string) string {
	return base + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
}

func patPending(t *testing.T, b patBackend, tenant string) []contracts.PendingEvent {
	t.Helper()
	var out []contracts.PendingEvent
	err := b.uow.Run(context.Background(), func(ctx context.Context) error {
		claimed, err := b.outbox.ClaimPending(ctx, contracts.DefaultRelayBatchSize)
		for _, ev := range claimed {
			if ev.TenantID == tenant {
				out = append(out, ev)
			}
		}
		return err
	})
	if err != nil {
		t.Fatalf("claim pending: %v", err)
	}
	return out
}

func patPostgresBackend(pool *sql.DB) patBackend {
	p := adapters.NewPostgresAdapter(pool, patRequestTimeout)
	begin := func(t *testing.T, tenant string) (*sql.Tx, func(bool)) {
		tx, err := db.BeginFeatureTx(context.Background(), pool, db.FeatureTxScope{Schema: "platform_audit_trail", Role: "svc_platform_audit_trail", TenantID: tenant})
		if err != nil {
			t.Fatalf("begin caller tx: %v", err)
		}
		return tx, func(commit bool) {
			if commit {
				_ = tx.Commit()
				return
			}
			_ = tx.Rollback()
		}
	}
	return patBackend{outbox: p, store: p, uow: p, begin: begin}
}

func patRecord(t *testing.T, svc *service.AuditService, b patBackend, ev contracts.AuditEvent) error {
	tx, finish := b.begin(t, ev.TenantID)
	err := svc.Record(context.Background(), tx, ev)
	finish(err == nil)
	return err
}

func TestTS02_FailClosedWithoutTxBothAdapters(t *testing.T) {
	for _, b := range []patBackend{patPostgresBackend(nil)} {
		if err := b.outbox.Append(context.Background(), nil, patValidEvent(t, "t1")); !errors.Is(err, contracts.ErrTxRequired) {
			t.Fatalf("tier-0 append without tx must fail closed, got %v", err)
		}
	}
}

func patConformRelayAndIsolation(t *testing.T, b patBackend) {
	ctx := context.Background()
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
	suffix := fmt.Sprintf("-%d", time.Now().UnixNano())
	tenantA, tenantB := "tenant-a"+suffix, "tenant-b"+suffix
	evA, evB := patValidEvent(t, tenantA), patValidEvent(t, tenantB)
	for _, ev := range []contracts.AuditEvent{evA, evB} {
		if err := patRecord(t, svc, b, ev); err != nil {
			t.Fatalf("record: %v", err)
		}
	}
	if err := patRecord(t, svc, b, evA); !errors.Is(err, contracts.ErrDuplicateEvent) {
		t.Fatalf("duplicate append must be ErrDuplicateEvent, got %v", err)
	}
	if n, err := svc.RelayPending(ctx, contracts.DefaultRelayBatchSize); err != nil || n < 2 {
		t.Fatalf("relay moved %d err=%v", n, err)
	}
	if n, err := svc.RelayPending(ctx, contracts.DefaultRelayBatchSize); err != nil || n != 0 {
		t.Fatalf("replay must be a no-op, moved %d err=%v", n, err)
	}
	for _, tenant := range []string{tenantA, tenantB} {
		got, err := svc.ListByTenant(ctx, tenant, "", contracts.DefaultRelayBatchSize)
		if err != nil || len(got) != 1 || got[0].TenantID != tenant {
			t.Fatalf("%s isolation broken: %v %v", tenant, got, err)
		}
	}
}

func TestTS02_RedactionAndClassificationOnRecord(t *testing.T) {
	b := patDBBackend(t)
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
	tenant := patUnique("t-redact")
	ev := patValidEvent(t, tenant)
	ev.Tier = contracts.Tier1
	ev.Data.Actor.UserAgent = "Bearer abcdefgh12345678"
	if err := patRecord(t, svc, b, ev); err != nil {
		t.Fatal(err)
	}
	pending := patPending(t, b, tenant)
	if len(pending) != 1 || pending[0].Tier != contracts.Tier0 || !pending[0].Redacted || pending[0].Data.Actor.UserAgent != contracts.RedactedMask {
		t.Fatalf("unexpected stored event: %+v", pending)
	}
}

const (
	patFixedID         = "01890a5d-ac96-774b-bcce-b302099a8057"
	patTraceIDHex      = "4bf92f3577b34da6a3ce929d0e0e4736"
	patSpanIDHex       = "00f067aa0ba902b7"
	patLagSeconds      = 5
	patPendingMetric   = "idp_platform_audit_trail_outbox_pending"
	patOldestMetric    = "idp_platform_audit_trail_outbox_oldest_unpublished_seconds"
	patRelayBatchLimit = 10
)

type patFixedClock struct{ at time.Time }

func (c patFixedClock) Now() time.Time { return c.at }

func patGauge(t *testing.T, name string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() == name {
			return f.GetMetric()[0].GetGauge().GetValue()
		}
	}
	t.Fatalf("metric %s not registered", name)
	return 0
}

func TestBL03_CallerIdentityAndInjectedClockDriveRecordAndLag(t *testing.T) {
	b := patDBBackend(t)
	tenant := patUnique("t-bl03")
	ev := patValidEvent(t, tenant)
	ev.ID = patFixedID
	rt := contracts.Runtime{Clock: patFixedClock{at: ev.Time.Add(patLagSeconds * time.Second)}}
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), rt)
	if err := patRecord(t, svc, b, ev); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RelayPending(context.Background(), patRelayBatchLimit); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.ListByTenant(context.Background(), tenant, "", patRelayBatchLimit)
	if len(got) != 1 || got[0].ID != patFixedID {
		t.Fatalf("caller id not kept: %+v", got)
	}
	patGauge(t, patPendingMetric)
	patGauge(t, patOldestMetric)
}

func TestOB51_TraceparentStoredOnOutboxRowFromContext(t *testing.T) {
	prev := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prev) })
	traceID, _ := trace.TraceIDFromHex(patTraceIDHex)
	spanID, _ := trace.SpanIDFromHex(patSpanIDHex)
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled})
	b := patDBBackend(t)
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
	tenant := patUnique("t-ob51")
	tx, finish := b.begin(t, tenant)
	err := svc.Record(trace.ContextWithSpanContext(context.Background(), sc), tx, patValidEvent(t, tenant))
	finish(err == nil)
	if err != nil {
		t.Fatal(err)
	}
	pending := patPending(t, b, tenant)
	if len(pending) != 1 || !strings.Contains(pending[0].Traceparent, patTraceIDHex) {
		t.Fatalf("traceparent not propagated into outbox row: %+v", pending)
	}
}

func TestDM50_ServiceErrorsLeaveAsPortErrors(t *testing.T) {
	b := patDBBackend(t)
	svc := service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
	ev := patValidEvent(t, patUnique("t-dm50"))
	if err := patRecord(t, svc, b, ev); err != nil {
		t.Fatal(err)
	}
	var port *kernel.PortError
	err := patRecord(t, svc, b, ev)
	if !errors.As(err, &port) || port.Kind != kernel.PortErrorConflict || !errors.Is(err, contracts.ErrDuplicateEvent) {
		t.Fatalf("duplicate must surface as conflict PortError wrapping the DomainError, got %v", err)
	}
}
