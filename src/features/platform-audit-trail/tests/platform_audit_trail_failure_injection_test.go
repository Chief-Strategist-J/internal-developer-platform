package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/domain/rules"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/ports"
	"internal-developer-platform/src/features/platform-audit-trail/internal/service"
)

const (
	patOverlongVerbLen = 100
	patTraceparent     = "00-" + patTraceIDHex + "-" + patSpanIDHex + "-01"
)

var errPatInjected = errors.New("injected ledger failure")

type patFailingStore struct {
	ports.AuditEventStorePort
	failID string
}

func (s patFailingStore) Insert(ctx context.Context, ev contracts.AuditEvent) (bool, error) {
	if ev.ID == s.failID {
		return false, errPatInjected
	}
	return s.AuditEventStorePort.Insert(ctx, ev)
}

func patService(b patBackend) *service.AuditService {
	return service.NewAuditService(b.outbox, b.store, b.uow, rules.NewRedactor(nil), contracts.DefaultRuntime())
}

func TestOC55_PoisonRowDoesNotBlockTheBatchMemory(t *testing.T) {
	b := patMemoryBackend()
	poison, good := patValidEvent(t, "t1"), patValidEvent(t, "t1")
	b.store = patFailingStore{AuditEventStorePort: b.store, failID: poison.ID}
	svc := patService(b)
	for _, ev := range []contracts.AuditEvent{poison, good} {
		if err := patRecord(t, svc, b, ev); err != nil {
			t.Fatal(err)
		}
	}
	n, err := svc.RelayPending(context.Background(), patRelayBatchLimit)
	if n != 1 || !errors.Is(err, errPatInjected) {
		t.Fatalf("good row must relay past the poison row: n=%d err=%v", n, err)
	}
	pending, _ := b.outbox.ClaimPending(context.Background(), patRelayBatchLimit)
	if len(pending) != 1 || pending[0].ID != poison.ID {
		t.Fatalf("poison row must stay pending: %+v", pending)
	}
}

func TestOC55_PostgresPoisonRowIsIsolatedBySavepoint(t *testing.T) {
	b := patPostgresBackend(patOpenDB(t))
	svc := patService(b)
	tenant := "tenant-poison-" + patValidEvent(t, "x").ID
	poison, good := patValidEvent(t, tenant), patValidEvent(t, tenant)
	poison.Data.Action.Verb = strings.Repeat("v", patOverlongVerbLen)
	t.Cleanup(func() {
		_ = b.uow.Run(context.Background(), func(ctx context.Context) error { return b.outbox.MarkPublished(ctx, tenant, poison.ID) })
	})
	for _, ev := range []contracts.AuditEvent{poison, good} {
		if err := patRecord(t, svc, b, ev); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.RelayPending(context.Background(), contracts.DefaultRelayBatchSize); !errors.Is(err, contracts.ErrInvalidEvent) {
		t.Fatalf("ledger rejection must surface as ErrInvalidEvent: %v", err)
	}
	got, err := svc.ListByTenant(context.Background(), tenant, "", patRelayBatchLimit)
	if err != nil || len(got) != 1 || got[0].ID != good.ID {
		t.Fatalf("only the good row must reach the ledger: %+v %v", got, err)
	}
	if _, err = svc.PruneOutbox(context.Background(), time.Hour); err != nil {
		t.Fatalf("prune: %v", err)
	}
}

func TestD03_PruneRemovesOnlyPublishedRows(t *testing.T) {
	b := patMemoryBackend()
	svc := patService(b)
	if err := patRecord(t, svc, b, patValidEvent(t, "t1")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RelayPending(context.Background(), patRelayBatchLimit); err != nil {
		t.Fatal(err)
	}
	if err := patRecord(t, svc, b, patValidEvent(t, "t1")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	removed, err := svc.PruneOutbox(context.Background(), time.Nanosecond)
	pending, _ := b.outbox.ClaimPending(context.Background(), patRelayBatchLimit)
	if err != nil || removed != 1 || len(pending) != 1 {
		t.Fatalf("removed=%d pending=%d err=%v", removed, len(pending), err)
	}
}

func TestI172_KillSwitchFailsClosedAndPausesRelay(t *testing.T) {
	b := patMemoryBackend()
	svc := patService(b).WithLimits(contracts.Limits{StoreDisabled: true})
	if err := patRecord(t, svc, b, patValidEvent(t, "t1")); !errors.Is(err, contracts.ErrStoreDisabled) {
		t.Fatalf("record must fail closed: %v", err)
	}
	if n, err := svc.RelayPending(context.Background(), patRelayBatchLimit); n != 0 || err != nil {
		t.Fatalf("relay must pause: %d %v", n, err)
	}
}

func TestDM80_EmptyEventIDRejectedAndPayloadLimitHonoured(t *testing.T) {
	b := patMemoryBackend()
	ev := patValidEvent(t, "t1")
	ev.ID = ""
	if err := patRecord(t, patService(b), b, ev); !errors.Is(err, contracts.ErrInvalidEvent) {
		t.Fatalf("empty id must be rejected so a retry cannot duplicate: %v", err)
	}
	small := patService(b).WithLimits(contracts.Limits{MaxPayloadBytes: 8})
	if err := patRecord(t, small, b, patValidEvent(t, "t1")); !errors.Is(err, contracts.ErrInvalidEvent) {
		t.Fatalf("configured payload limit ignored: %v", err)
	}
}

func TestOB52_RelayItemSpanLinksToOrigin(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	prevProvider, prevPropagator := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevProvider)
		otel.SetTextMapPropagator(prevPropagator)
	})
	b := patMemoryBackend()
	svc := patService(b)
	ev := patValidEvent(t, "t1")
	ev.Traceparent = patTraceparent
	if err := patRecord(t, svc, b, ev); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RelayPending(context.Background(), patRelayBatchLimit); err != nil {
		t.Fatal(err)
	}
	for _, span := range recorder.Ended() {
		if span.Name() == contracts.SpanRelayEvent {
			if !span.Parent().IsValid() || len(span.Links()) != 1 || span.Links()[0].SpanContext.TraceID().String() != patTraceIDHex {
				t.Fatalf("relay item span must be a child linked to its origin: %+v", span.Links())
			}
			return
		}
	}
	t.Fatal("relay item span not recorded")
}

func TestDM50_EveryDomainCodeIsADeclaredProblemType(t *testing.T) {
	raw, err := os.ReadFile("../../../api/contracts/problems/problem-types.yaml")
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{contracts.CodeInvalidEvent, contracts.CodeAppendOnly, contracts.CodeDuplicateEvent, contracts.CodeTxRequired, contracts.CodeInternal, contracts.CodeStoreDisabled}
	for _, code := range codes {
		if !strings.Contains(string(raw), "\n  "+code+":\n") {
			t.Errorf("%s missing from problem-types.yaml", code)
		}
	}
}

type patSchema struct {
	Properties map[string]patSchema `json:"properties"`
}

func patTagNames(v any) []string {
	typ := reflect.TypeOf(v)
	var out []string
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func TestAP60_EventSchemaMatchesWireTypes(t *testing.T) {
	raw, err := os.ReadFile("../../../api/contracts/asyncapi/platform-audit-trail/v1/audit.recorded.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema patSchema
	if err = json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	payload := schema.Properties["payload"].Properties
	cases := map[string]struct {
		schema patSchema
		wire   any
	}{
		"headers": {schema.Properties["headers"], contracts.Headers{}},
		"payload": {schema.Properties["payload"], contracts.EventData{}},
		"actor":   {payload["actor"], contracts.Actor{}},
		"action":  {payload["action"], contracts.Action{}},
		"target":  {payload["target"], contracts.TargetResource{}},
		"outcome": {payload["outcome"], contracts.Outcome{}},
	}
	for name, c := range cases {
		var got []string
		for key := range c.schema.Properties {
			got = append(got, key)
		}
		slices.Sort(got)
		if !slices.Equal(got, patTagNames(c.wire)) {
			t.Errorf("%s: schema %v, wire %v", name, got, patTagNames(c.wire))
		}
	}
}

func FuzzRedactJSON(f *testing.F) {
	f.Add([]byte(`{"actor":{"user_agent":"Bearer abcdefgh12345678"}}`))
	f.Add([]byte(`[1,"123-45-6789",null]`))
	redactor := rules.NewRedactor(nil)
	f.Fuzz(func(t *testing.T, raw []byte) {
		out, _, err := redactor.RedactJSON(raw)
		if err == nil && !json.Valid(out) {
			t.Fatalf("redaction produced invalid JSON: %q", out)
		}
	})
}

func FuzzFromRow(f *testing.F) {
	f.Add(`{"actor":{"subject_id":"a"}}`, `{"schema_version":"v1"}`)
	f.Fuzz(func(_ *testing.T, payload, headers string) {
		_, _ = contracts.FromRow(contracts.Row{Payload: payload, Headers: headers})
	})
}
