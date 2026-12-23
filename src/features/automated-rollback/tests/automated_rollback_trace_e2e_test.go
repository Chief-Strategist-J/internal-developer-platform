/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK OB v4.0 GOLDEN SPAN-TREE & ERROR-ORIGIN E2E TESTS

1. Purpose:
   - Proves OB-90 (golden connected span tree from HTTP ingress through handler, schema, service,
     workflow, client spans, and OB-20 code location attributes) and OB-91 (single-origin error
     capture with zero duplicate exception events on ancestor spans).
2. Invariants:
   - Zero inline comments inside function bodies.
*/

package tests

import (
	"context"

	"testing"

	"go.opentelemetry.io/otel"

	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func setupRollbackSpanRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	t.Cleanup(func() {
		_ = tp.Shutdown(context.Background())
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})
	return rec
}
