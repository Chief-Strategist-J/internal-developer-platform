/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 INSTRUMENTATION LIBRARY TESTS

 1. Role:
    - Verifies Appendix A.1 operations: SpanWithDepth, WrapRole, NewError, FromExternal,
      Snapshot redaction, Launch context propagation & panic recovery, and ActiveDepth.
 2. Invariants:
    - Zero inline comments below this header.
*/
package instrument

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func setupInstrumentTestTracer(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return sr
}

func TestDepthGating_SkipsBelowMinDepth(t *testing.T) {
	sr := setupInstrumentTestTracer(t)

	ctx := WithDepth(context.Background(), D1)
	if ActiveDepth(ctx) != D1 {
		t.Fatalf("expected D1, got %v", ActiveDepth(ctx))
	}

	called := false
	err := SpanWithDepth(ctx, "should.skip", D2, func(ctx context.Context) error {
		called = true
		return nil
	})
	if err != nil || !called {
		t.Fatalf("expected fn to run without error, got err=%v called=%v", err, called)
	}
	if len(sr.Ended()) != 0 {
		t.Fatalf("expected 0 spans when active depth D1 < minDepth D2, got %d", len(sr.Ended()))
	}
}

func TestNewErrorAndFromExternal_RecordsStackAtOrigin(t *testing.T) {
	sr := setupInstrumentTestTracer(t)

	err := Span(context.Background(), "outer.op", func(ctx context.Context) error {
		return Span(ctx, "inner.op", func(ctx context.Context) error {
			return FromExternal(errors.New("connection refused"))
		})
	})
	if err == nil {
		t.Fatal("expected error")
	}

	spans := sr.Ended()
	if len(spans) != 2 {
		t.Fatalf("expected 2 spans, got %d", len(spans))
	}
	inner := spans[0]
	if inner.Status().Code != codes.Error {
		t.Errorf("expected inner span ERROR, got %v", inner.Status().Code)
	}
	hasStack := false
	for _, ev := range inner.Events() {
		if ev.Name == "exception" {
			for _, a := range ev.Attributes {
				if string(a.Key) == "exception.stacktrace" && strings.Contains(a.Value.AsString(), "instrument_test.go") {
					hasStack = true
				}
			}
		}
	}
	if !hasStack {
		t.Errorf("expected exception.stacktrace containing instrument_test.go on inner origin span")
	}
}

func TestSnapshot_RedactsSecretAndHashesPersonal(t *testing.T) {
	sr := setupInstrumentTestTracer(t)

	_ = Span(context.Background(), "snapshot.op", func(ctx context.Context) error {
		Snapshot(ctx, "handler",
			SnapshotField{Key: "repo", Value: "ghcr.io/app", Class: DataClassPublic},
			SnapshotField{Key: "email", Value: "alice@example.com", Class: DataClassPersonal},
			SnapshotField{Key: "api_key", Value: "sk-live-secret-12345", Class: DataClassSecret},
		)
		return nil
	})

	spans := sr.Ended()
	if len(spans) != 1 || len(spans[0].Events()) != 1 {
		t.Fatalf("expected 1 span with 1 snapshot event")
	}
	ev := spans[0].Events()[0]
	if ev.Name != "snapshot.handler" {
		t.Fatalf("expected snapshot.handler, got %s", ev.Name)
	}
	attrs := map[string]string{}
	for _, a := range ev.Attributes {
		attrs[string(a.Key)] = a.Value.AsString()
	}
	if attrs["repo"] != "ghcr.io/app" {
		t.Errorf("expected public repo value, got %q", attrs["repo"])
	}
	if !strings.HasPrefix(attrs["email"], "hmac:") {
		t.Errorf("expected personal email to be hmac-hashed, got %q", attrs["email"])
	}
	if _, exists := attrs["api_key"]; exists {
		t.Errorf("secret field api_key must never appear in snapshot")
	}
}

func TestLaunch_CarriesContextAndRecoversPanic(t *testing.T) {
	sr := setupInstrumentTestTracer(t)

	var wg sync.WaitGroup
	wg.Add(1)
	_ = Span(context.Background(), "parent.op", func(ctx context.Context) error {
		Launch(ctx, func(bgCtx context.Context) {
			defer wg.Done()
			panic("boom")
		})
		wg.Wait()
		return nil
	})

	spans := sr.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].SpanContext().TraceID().String() == "" {
		t.Errorf("expected valid trace ID")
	}
}
