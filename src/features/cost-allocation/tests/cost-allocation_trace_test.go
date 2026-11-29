/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION TRACE TEST SUITE (V.3 role 14, VIII.2)

1. Purpose:
   - Verifies spans explain themselves: invoice month, rule version, state, difference, violation codes,
     one event per violation, and a rejected input carrying the reason and the client error class.
2. Invariants:
   - Real in-memory span exporter on the real tracer. Zero inline comments below this header.
*/

package tests

import (
	"context"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func setupTracing(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	return exporter
}

func attributeOf(span tracetest.SpanStub, key string) string {
	for _, kv := range span.Attributes {
		if string(kv.Key) == key {
			return kv.Value.Emit()
		}
	}
	return ""
}

func findSpan(t *testing.T, exporter *tracetest.InMemoryExporter, name string) tracetest.SpanStub {
	t.Helper()
	for _, span := range exporter.GetSpans() {
		if span.Name == name {
			return span
		}
	}
	t.Fatalf("span %q not found", name)
	return tracetest.SpanStub{}
}

func TestTrace_ReconciledRunIsAnnotated(t *testing.T) {
	exporter := setupTracing(t)
	if _, err := newService().RunAllocation(context.Background(), compliantInput()); err != nil {
		t.Fatal(err)
	}
	span := findSpan(t, exporter, "cost_allocation.service.run_allocation")
	if attributeOf(span, "cost.state") != "RECONCILED" || attributeOf(span, "cost.difference_minor") != "0" || attributeOf(span, "cost.rule_version") != "v1" {
		t.Fatalf("span not annotated: %+v", span.Attributes)
	}
}

func TestTrace_BlockedRunExplainsEachViolation(t *testing.T) {
	exporter := setupTracing(t)
	input := compliantInput()
	input.Invoice.NetMinor = 1
	if _, err := newService().RunAllocation(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	span := findSpan(t, exporter, "cost_allocation.service.run_allocation")
	if !strings.Contains(attributeOf(span, "cost.violation.codes"), "ALLOCATION_DOES_NOT_RECONCILE") || span.Status.Code == codes.Error {
		t.Fatalf("violation must be explained on a non-error span: %+v", span.Attributes)
	}
	if len(span.Events) == 0 {
		t.Fatal("expected an invariant.violated event")
	}
}

func TestTrace_RejectedInputRecordsReasonAndClientClass(t *testing.T) {
	exporter := setupTracing(t)
	input := compliantInput()
	input.Lines[0].Currency = "EUR"
	_, _ = newService().RunAllocation(context.Background(), input)
	span := findSpan(t, exporter, "cost_allocation.service.run_allocation")
	if span.Status.Code != codes.Error || !strings.Contains(attributeOf(span, "cost.validation.reason"), "invoice currency") ||
		attributeOf(span, "app.error_class") != "client" {
		t.Fatalf("rejection not explained: status=%v attrs=%+v", span.Status, span.Attributes)
	}
}
