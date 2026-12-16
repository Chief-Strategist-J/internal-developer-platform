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
	"bytes"
	"context"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	restv1 "internal-developer-platform/src/features/automated-rollback/internal/api/rest/v1"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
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

func TestAutomatedRollback_EndToEndGoldenSpanTreeAndOriginError(t *testing.T) {
	rec := setupRollbackSpanRecorder(t)
	repo := adapters.NewMemoryRepositoryAdapter()
	fk := adapters.NewFakeControlPlaneAdapter()
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: testPolicy(), Wait: noWait, Spawn: runInline,
	})
	router := restv1.NewAutomatedRollbackRouter(restv1.NewAutomatedRollbackHandler(svc), nil, middleware.NewIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)
	wrapped := observability.IngressTelemetryMiddleware(mux)

	traceID := "5bf92f3577b34da6a3ce929d0e0e4737"
	body := `{"serviceName":"payments-trace","rolloutId":"roll-1","abortedSha":"abcdef12","targetSha":"12345678","mode":"CANARY_ABORT","reason":"latency spike","quarantinePod":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/automated-rollback/rollbacks", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Id", "t-trace")
	req.Header.Set("Idempotency-Key", "rb-trace-e2e-1")
	req.Header.Set("Traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")
	rr := httptest.NewRecorder()
	middlewaretest.As(wrapped).ServeHTTP(rr, req)
	require.Equal(t, http.StatusAccepted, rr.Code)
	require.Equal(t, traceID, rr.Header().Get("X-Trace-Id"))

	spans := rec.Ended()
	expected := map[string]bool{
		"automated-rollback.handler.trigger_rollback":        false,
		"automated-rollback.service.trigger_rollback":        false,
		"automated-rollback.schema.from_api":                 false,
		"automated-rollback.rules.post_promotion":            false,
		"automated-rollback.workflow.set_canary_weight_zero": false,
		"automated-rollback.rules.apply_freeze_breaker":      false,
	}
	for _, sp := range spans {
		require.Equal(t, traceID, sp.SpanContext().TraceID().String())
		if _, ok := expected[sp.Name()]; ok {
			expected[sp.Name()] = true
			hasFile, hasLine := false, false
			for _, a := range sp.Attributes() {
				if a.Key == "code.file.path" && strings.HasPrefix(a.Value.AsString(), "internal-developer-platform/") {
					hasFile = true
				}
				if a.Key == "code.line.number" && a.Value.AsInt64() > 0 {
					hasLine = true
				}
			}
			require.True(t, hasFile && hasLine, "missing OB-20 code attrs on %s", sp.Name())
		}
	}
	for name, seen := range expected {
		require.True(t, seen, "golden span tree missing %s", name)
	}

	failBody := `{"serviceName":"payments-trace","rolloutId":"roll-2","abortedSha":"abcdef12","targetSha":"12345678","mode":"POST_PROMOTION","reason":"bad schema","newWritesReadableByOldVersion":false}`
	errTraceID := "6bf92f3577b34da6a3ce929d0e0e4738"
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/automated-rollback/rollbacks", bytes.NewBufferString(failBody))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-Tenant-Id", "t-trace")
	req2.Header.Set("Idempotency-Key", "rb-trace-e2e-2")
	req2.Header.Set("Traceparent", "00-"+errTraceID+"-00f067aa0ba902b7-01")
	rr2 := httptest.NewRecorder()
	middlewaretest.As(wrapped).ServeHTTP(rr2, req2)
	require.Equal(t, http.StatusUnprocessableEntity, rr2.Code)
	require.Equal(t, errTraceID, rr2.Header().Get("X-Trace-Id"))

	errSpans := map[string]bool{
		"automated-rollback.rules.post_promotion":     false,
		"automated-rollback.service.trigger_rollback": false,
		"automated-rollback.handler.trigger_rollback": false,
	}
	excCount := 0
	for _, sp := range rec.Ended() {
		if sp.SpanContext().TraceID().String() != errTraceID {
			continue
		}
		if _, isErrChain := errSpans[sp.Name()]; isErrChain {
			errSpans[sp.Name()] = true
			require.Equal(t, codes.Error, sp.Status().Code, "ancestor/origin span %s must be ERROR", sp.Name())
		}
		if sp.Name() == "automated-rollback.schema.from_api" {
			require.Equal(t, codes.Ok, sp.Status().Code, "schema parse succeeded before rule rejection")
		}
		for _, ev := range sp.Events() {
			if ev.Name == "exception" {
				excCount++
			}
		}
	}
	for name, seen := range errSpans {
		require.True(t, seen, "error trace missing %s", name)
	}
	require.Equal(t, 1, excCount, "OB-30/OB-31: error trace must record exactly 1 exception event at origin")
}

func TestAutomatedRollback_PostgresFullSpanTreeWithOutbox(t *testing.T) {
	db := openRollbackDB(t)
	rec := setupRollbackSpanRecorder(t)
	repo := adapters.NewPostgresRepositoryAdapter(db)
	fk := adapters.NewFakeControlPlaneAdapter()
	svc := service.NewAutomatedRollbackService(service.ServiceDeps{
		Repo: repo, Rollout: fk, GitOps: fk, GitRevert: fk, Signals: fk, Policy: testPolicy(), Wait: noWait, Spawn: runInline,
	})
	router := restv1.NewAutomatedRollbackRouter(restv1.NewAutomatedRollbackHandler(svc), nil, middleware.NewIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)
	wrapped := observability.IngressTelemetryMiddleware(mux)

	traceID := "7bf92f3577b34da6a3ce929d0e0e4739"
	body := `{"serviceName":"payments-pg-trace","rolloutId":"roll-pg-` + strconv.FormatInt(time.Now().UnixNano(), 10) + `","abortedSha":"abcdef12","targetSha":"12345678","mode":"CANARY_ABORT","reason":"db trace verify"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/automated-rollback/rollbacks", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Id", "t-pg-trace")
	req.Header.Set("Idempotency-Key", "rb-pg-trace-1")
	req.Header.Set("Traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")
	rr := httptest.NewRecorder()
	middlewaretest.As(wrapped).ServeHTTP(rr, req)
	require.Equal(t, http.StatusAccepted, rr.Code)

	required := map[string]bool{
		"automated-rollback.uow.save_rollback_and_freeze": false,
		"automated-rollback.repository.save":              false,
		"db.insert automated_rollback.rollback_events":    false,
		"automated-rollback.outbox.append":                false,
	}
	for _, sp := range rec.Ended() {
		if sp.SpanContext().TraceID().String() != traceID {
			continue
		}
		if _, ok := required[sp.Name()]; ok {
			required[sp.Name()] = true
		}
	}
	for name, seen := range required {
		require.True(t, seen, "Postgres E2E span tree missing %s", name)
	}
}
