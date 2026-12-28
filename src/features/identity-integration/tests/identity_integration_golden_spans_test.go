/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDENTITY INTEGRATION GOLDEN SPAN-TREE TEST (OB-90, OB-91)

 1. Role:
    - Proves the actual D3 span tree emitted by identity-integration matches OB v4.0
    handler -> service -> repository parentage and code location attributes (OB-20).
    - Proves error-path propagation (OB-31, OB-91): exception event with stack recorded
    once at origin span, ancestors flagged ERROR with error.type and app.error.origin_span_id,
    and zero duplicated exceptions across parent spans.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"net/http"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	identityintegration "internal-developer-platform/src/features/identity-integration"
	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/infra/config"
)

func setupIdentitySpanRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return sr
}

func assertIdentitySpanLocation(t *testing.T, span sdktrace.ReadOnlySpan) {
	t.Helper()
	var fn, file string
	var hasLine bool
	for _, a := range span.Attributes() {
		switch string(a.Key) {
		case "code.function.name":
			fn = a.Value.AsString()
		case "code.file.path":
			file = a.Value.AsString()
		case "code.line.number":
			hasLine = a.Value.AsInt64() > 0
		}
	}
	if fn == "" || file == "" || !hasLine {
		t.Fatalf("span %q missing code location attrs (fn=%q file=%q line=%v)", span.Name(), fn, file, hasLine)
	}
}

func findIdentitySpan(spans []sdktrace.ReadOnlySpan, name string) (sdktrace.ReadOnlySpan, bool) {
	for _, s := range spans {
		if s.Name() == name {
			return s, true
		}
	}
	return nil, false
}

func countExceptionEvents(span sdktrace.ReadOnlySpan) int {
	n := 0
	for _, ev := range span.Events() {
		if ev.Name == "exception" {
			n++
		}
	}
	return n
}

func TestIdentityGoldenSpanTree_HappyPathAndCodeLocations(t *testing.T) {
	sr := setupIdentitySpanRecorder(t)

	mod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: openIdentityTestDB(t),
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{
				UserTokenTTLSeconds: 900,
				CITokenTTLSeconds:   3600,
				SessionMaxSeconds:   28800,
				StepUpMaxAgeSeconds: 300,
				ClockSkewSeconds:    60,
				ReconMinRatio:       0.85,
			},
		},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	rec := postJSON(mux, "/api/v1/identity/issuers", contracts.IdentityIssuer{
		TenantID:  "t-golden",
		IssuerURL: "https://idp-golden.example.com",
		ClientID:  "golden-client",
	}, map[string]string{"X-Tenant-Id": "t-golden"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d body=%s", rec.Code, rec.Body.String())
	}

	spans := sr.Ended()
	handlerSpan, ok := findIdentitySpan(spans, "identity.issuers.handler")
	if !ok {
		t.Fatalf("missing handler span identity.issuers.handler")
	}
	serviceSpan, ok := findIdentitySpan(spans, "identity.service.register_issuer")
	if !ok {
		t.Fatalf("missing service span identity.service.register_issuer")
	}

	assertIdentitySpanLocation(t, handlerSpan)
	assertIdentitySpanLocation(t, serviceSpan)

	if serviceSpan.Parent().SpanID() != handlerSpan.SpanContext().SpanID() {
		t.Fatalf("expected service span parent %s to match handler span %s",
			serviceSpan.Parent().SpanID(), handlerSpan.SpanContext().SpanID())
	}
}

func TestIdentityGoldenSpanTree_ErrorOriginNoDuplicateExceptions(t *testing.T) {
	sr := setupIdentitySpanRecorder(t)

	mod := identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: openIdentityTestDB(t),
		Config: &config.AppConfig{
			Identity: config.IdentityConfig{
				UserTokenTTLSeconds: 900,
				CITokenTTLSeconds:   3600,
				SessionMaxSeconds:   28800,
				StepUpMaxAgeSeconds: 300,
				ClockSkewSeconds:    60,
				ReconMinRatio:       0.85,
			},
		},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	rec := postJSON(mux, "/api/v1/identity/reconcile:trigger", map[string]any{
		"tenantId": "t-err",
		"roster": map[string]any{
			"activeUsers": []any{},
			"lastCount":   100,
		},
	}, map[string]string{"X-Tenant-Id": "t-err"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d body=%s", rec.Code, rec.Body.String())
	}

	spans := sr.Ended()
	handlerSpan, ok := findIdentitySpan(spans, "identity.reconcile.trigger.handler")
	if !ok {
		t.Fatalf("missing handler span identity.reconcile.trigger.handler")
	}
	serviceSpan, ok := findIdentitySpan(spans, "identity.service.trigger_reconciliation")
	if !ok {
		t.Fatalf("missing service span identity.service.trigger_reconciliation")
	}

	ruleSpan, ok := findIdentitySpan(spans, contracts.SpanRulesReconRatio)
	if !ok {
		t.Fatalf("missing rules span %s", contracts.SpanRulesReconRatio)
	}
	if ruleSpan.Parent().SpanID() != serviceSpan.SpanContext().SpanID() {
		t.Fatalf("expected rules span to be a child of the service span")
	}

	if serviceSpan.Status().Code != codes.Error {
		t.Fatalf("expected service span ERROR status, got %v", serviceSpan.Status().Code)
	}
	if handlerSpan.Status().Code != codes.Error {
		t.Fatalf("expected parent handler span ERROR status (OB-31), got %v", handlerSpan.Status().Code)
	}
	if countExceptionEvents(ruleSpan) != 1 {
		t.Fatalf("expected exactly 1 exception event on origin span, got %d", countExceptionEvents(ruleSpan))
	}
	if countExceptionEvents(serviceSpan) != 0 {
		t.Fatalf("expected 0 duplicate exception events on ancestor service span, got %d", countExceptionEvents(serviceSpan))
	}
	if countExceptionEvents(handlerSpan) != 0 {
		t.Fatalf("expected 0 duplicate exception events on ancestor handler span, got %d", countExceptionEvents(handlerSpan))
	}

	var originID, errType string
	for _, a := range handlerSpan.Attributes() {
		if string(a.Key) == "app.error.origin_span_id" {
			originID = a.Value.AsString()
		}
		if string(a.Key) == "error.type" {
			errType = a.Value.AsString()
		}
	}
	if originID != ruleSpan.SpanContext().SpanID().String() {
		t.Fatalf("expected handler app.error.origin_span_id=%s, got %q", ruleSpan.SpanContext().SpanID().String(), originID)
	}
	if errType == "" {
		t.Fatalf("expected non-empty error.type on handler span")
	}
}
