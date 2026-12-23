/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT OB v4.0 TELEMETRY TESTS

 1. Role:
    - Verifies OB v4.0 instrumentation using sdktrace/tracetest.SpanRecorder:
    * Golden span tree parentage across REST API -> Service -> Workflow/Rules/Machine/CRD/PromQL/Notifier.
    * Source-location attributes (code.function.name, code.file.path, code.line.number > 0).
    * Personal-data HMAC redaction and secret omission in snapshot.override.created.
    * OB-91 single-origin exception stacktrace recording + app.error.origin_span_id propagation.
 2. Invariants:
    - Zero inline comments below package declaration; <= 30 non-blank lines and <= 5 params per func.
*/
package tests

import (
	"context"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"net/http"
	"strings"
	"testing"
)

func setupSLOSpanRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		_ = tp.Shutdown(context.Background())
		otel.SetTracerProvider(prev)
	})
	return sr
}

func findSLOEndedSpan(t *testing.T, spans []sdktrace.ReadOnlySpan, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	for _, s := range spans {
		if s.Name() == name {
			return s
		}
	}
	t.Fatalf("OB-90: missing span %q", name)
	return nil
}

func countSLOSpanExceptions(s sdktrace.ReadOnlySpan) int {
	n := 0
	for _, ev := range s.Events() {
		if ev.Name == "exception" {
			n++
		}
	}
	return n
}

func assertSLOReadOnlySpanLocation(t *testing.T, s sdktrace.ReadOnlySpan) {
	t.Helper()
	var fn, file string
	var line int64
	for _, kv := range s.Attributes() {
		switch string(kv.Key) {
		case "code.function.name":
			fn = kv.Value.AsString()
		case "code.file.path":
			file = kv.Value.AsString()
		case "code.line.number":
			line = kv.Value.AsInt64()
		}
	}
	if fn == "" || file == "" || line <= 0 {
		t.Fatalf("OB-20: span %q missing code location attrs", s.Name())
	}
}

func assertGoldenCreateSLOSpanTree(t *testing.T, spans []sdktrace.ReadOnlySpan) {
	t.Helper()
	apiSpan := findSLOEndedSpan(t, spans, "slo_management.api.create_slo")
	schemaSpan := findSLOEndedSpan(t, spans, "slo-management.schema.create_slo_to_domain")
	svcSpan := findSLOEndedSpan(t, spans, "slo_management.service.create_slo")
	rulesSpan := findSLOEndedSpan(t, spans, "slo-management.rules.validate_slo_spec")
	if schemaSpan.Parent().SpanID() != apiSpan.SpanContext().SpanID() {
		t.Fatalf("OB-90: expected schema parent %s, got %s", apiSpan.SpanContext().SpanID(), schemaSpan.Parent().SpanID())
	}
	if svcSpan.Parent().SpanID() != apiSpan.SpanContext().SpanID() {
		t.Fatalf("OB-90: expected service parent %s, got %s", apiSpan.SpanContext().SpanID(), svcSpan.Parent().SpanID())
	}
	if rulesSpan.Parent().SpanID() != svcSpan.SpanContext().SpanID() {
		t.Fatalf("OB-90: expected rules parent %s, got %s", svcSpan.SpanContext().SpanID(), rulesSpan.Parent().SpanID())
	}
	for _, s := range []sdktrace.ReadOnlySpan{apiSpan, schemaSpan, svcSpan, rulesSpan} {
		assertSLOReadOnlySpanLocation(t, s)
	}
}

func assertOriginErrorOnceAcrossSLOREST(t *testing.T, mux *http.ServeMux, hdrs map[string]string) {
	t.Helper()
	sr := setupSLOSpanRecorder(t)
	badDTO := buildCreateSLODTO()
	badDTO.TargetPpm = 1000000
	hdrs["Idempotency-Key"] = "t-bad-slo"
	rec := doSLOReq(mux, http.MethodPost, contracts.RouteSLODefinitions, badDTO, hdrs)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on out-of-range targetPpm, got %d", rec.Code)
	}
	spans := sr.Ended()
	origin := findSLOEndedSpan(t, spans, "slo-management.rules.validate_slo_spec")
	svcSpan := findSLOEndedSpan(t, spans, "slo_management.service.create_slo")
	apiSpan := findSLOEndedSpan(t, spans, "slo_management.api.create_slo")
	if countSLOSpanExceptions(origin) != 1 || countSLOSpanExceptions(svcSpan) != 0 || countSLOSpanExceptions(apiSpan) != 0 {
		t.Fatalf("OB-91: expected 1 exception on origin, 0 on ancestors (got origin=%d svc=%d api=%d)", countSLOSpanExceptions(origin), countSLOSpanExceptions(svcSpan), countSLOSpanExceptions(apiSpan))
	}
	assertSLOOriginAttrs(t, svcSpan, origin.SpanContext().SpanID().String())
	assertSLOOriginAttrs(t, apiSpan, origin.SpanContext().SpanID().String())
}

func assertSLOOriginAttrs(t *testing.T, sp sdktrace.ReadOnlySpan, wantOriginID string) {
	t.Helper()
	if sp.Status().Code != codes.Error {
		t.Fatalf("OB-31: span %s expected ERROR status, got %v", sp.Name(), sp.Status().Code)
	}
	var gotOrigin, gotErrType string
	for _, kv := range sp.Attributes() {
		if string(kv.Key) == "app.error.origin_span_id" {
			gotOrigin = kv.Value.AsString()
		}
		if string(kv.Key) == "error.type" {
			gotErrType = kv.Value.AsString()
		}
	}
	if gotOrigin != wantOriginID || gotErrType == "" {
		t.Fatalf("OB-91: span %s origin=%q (want %q) errType=%q", sp.Name(), gotOrigin, wantOriginID, gotErrType)
	}
}

func assertOverrideSnapshotRedacted(t *testing.T, spans []sdktrace.ReadOnlySpan, rawToken string) {
	t.Helper()
	sp := findSLOEndedSpan(t, spans, "slo_management.service.create_override")
	for _, ev := range sp.Events() {
		if ev.Name == "snapshot.override.created" {
			for _, kv := range ev.Attributes {
				if string(kv.Key) == "approved.by" && !strings.HasPrefix(kv.Value.AsString(), "hmac:") {
					t.Fatalf("OB-42: approved.by was not HMAC-redacted: %s", kv.Value.AsString())
				}
				if string(kv.Key) == "override.token" || strings.Contains(kv.Value.AsString(), rawToken) {
					t.Fatal("OB-42: secret override.token must be omitted from snapshot")
				}
			}
			return
		}
	}
	t.Fatal("missing snapshot.override.created event")
}
