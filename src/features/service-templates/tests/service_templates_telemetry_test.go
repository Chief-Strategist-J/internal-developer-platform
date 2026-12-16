/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES OB v4.0 TELEMETRY TESTS

 1. Role:
    - Verifies OB v4.0 instrumentation using sdktrace/tracetest.InMemoryExporter:
      * Layered spans across service, rules, machine, workflow, renderer, policy, and merge3.
      * Source-location attributes (code.function.name, code.file.path, code.line.number).
      * Personal-data HMAC redaction in snapshot.instantiate.request.
      * Origin error recording and app.error.origin_span_id propagation.
 2. Invariants:
    - Zero comments below package declaration; <= 30 lines and <= 5 params per function.
*/
package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/shared/types"
)

func setupSTTracing(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return exporter
}

func findSpanByName(spans []tracetest.SpanStub, name string) (tracetest.SpanStub, bool) {
	for _, s := range spans {
		if s.Name == name {
			return s, true
		}
	}
	return tracetest.SpanStub{}, false
}

func spanAttrValue(span tracetest.SpanStub, key string) string {
	for _, kv := range span.Attributes {
		if string(kv.Key) == key {
			return kv.Value.Emit()
		}
	}
	return ""
}

func TestTelemetry_PublishAndInstantiateEmitGoldenSpansAndRedactedSnapshots(t *testing.T) {
	exp := setupSTTracing(t)
	h := newTestHarness(t)
	ctx := context.Background()
	pub, err := h.svc.PublishTemplate(ctx, compliantTemplateInput())
	if err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	if _, err := h.svc.InstantiateService(ctx, buildSampleInstantiateCmd(pub.ID, "trace-svc")); err != nil {
		t.Fatalf("instantiate failed: %v", err)
	}
	spans := exp.GetSpans()
	for _, expected := range []string{
		"service_templates.service.publish_template",
		"service-templates.rules.publish_gates",
		"service-templates.machine.template_lifecycle",
		"service_templates.service.instantiate",
		"service-templates.workflow.prepare_instantiation",
		"renderer.service_templates.sandbox",
		"policy.service_templates.cel_evaluate",
	} {
		sp, ok := findSpanByName(spans, expected)
		if !ok {
			t.Fatalf("missing expected span %s", expected)
		}
		if spanAttrValue(sp, "code.function.name") == "" || spanAttrValue(sp, "code.file.path") == "" {
			t.Fatalf("span %s missing code location attributes", expected)
		}
	}
	assertSnapshotRedacted(t, spans)
}

func assertSnapshotRedacted(t *testing.T, spans []tracetest.SpanStub) {
	t.Helper()
	sp, ok := findSpanByName(spans, "service_templates.service.instantiate")
	if !ok {
		t.Fatal("missing instantiate span")
	}
	for _, ev := range sp.Events {
		if ev.Name == "snapshot.instantiate.request" {
			for _, kv := range ev.Attributes {
				if string(kv.Key) == "requested.by" && !strings.HasPrefix(kv.Value.AsString(), "hmac:") {
					t.Fatalf("personal field requested.by was not HMAC-redacted: %s", kv.Value.AsString())
				}
			}
			return
		}
	}
	t.Fatal("missing snapshot.instantiate.request event")
}

func TestTelemetry_FailureRecordsOriginSpanAndErrorStatus(t *testing.T) {
	exp := setupSTTracing(t)
	h := newTestHarness(t)
	badTpl := compliantTemplateInput()
	badTpl.TagSignature = ""
	if _, err := h.svc.PublishTemplate(context.Background(), badTpl); err == nil {
		t.Fatal("expected publish failure")
	}
	sp, ok := findSpanByName(exp.GetSpans(), "service_templates.service.publish_template")
	if !ok || sp.Status.Code != codes.Error || spanAttrValue(sp, "app.error.origin_span_id") == "" {
		t.Fatalf("expected error status + origin_span_id on failed publish span, got ok=%v status=%v", ok, sp.Status)
	}
	rulesSp, rOk := findSpanByName(exp.GetSpans(), "service-templates.rules.publish_gates")
	if !rOk || !spanHasExceptionStack(rulesSp) {
		t.Fatalf("expected origin span exception.stacktrace event on rules span, got ok=%v events=%+v", rOk, rulesSp.Events)
	}
}

func spanHasExceptionStack(sp tracetest.SpanStub) bool {
	for _, ev := range sp.Events {
		if ev.Name == "exception" {
			for _, kv := range ev.Attributes {
				if string(kv.Key) == "exception.stacktrace" && kv.Value.AsString() != "" {
					return true
				}
			}
		}
	}
	return false
}

func setupSTSpanRecorder(t *testing.T) *tracetest.SpanRecorder {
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

func findEndedSpan(t *testing.T, spans []sdktrace.ReadOnlySpan, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	for _, s := range spans {
		if s.Name() == name {
			return s
		}
	}
	t.Fatalf("OB-90: missing span %q", name)
	return nil
}

func countSpanExceptions(s sdktrace.ReadOnlySpan) int {
	n := 0
	for _, ev := range s.Events() {
		if ev.Name == "exception" {
			n++
		}
	}
	return n
}

func assertReadOnlySpanLocation(t *testing.T, s sdktrace.ReadOnlySpan) {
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

func TestTelemetry_GoldenSpanTreeParentageAndOriginErrorOnce(t *testing.T) {
	sr := setupSTSpanRecorder(t)
	mux, _ := newTestHTTPMux(t)
	pubRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, buildPublishDTO())
	if pubRec.Code != http.StatusCreated {
		t.Fatalf("publish failed: %d %s", pubRec.Code, pubRec.Body.String())
	}
	var env types.ApiResponse
	_ = json.Unmarshal(pubRec.Body.Bytes(), &env)
	tplID := env.Data.(map[string]any)["id"].(string)
	sr = setupSTSpanRecorder(t)
	instRec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplatesPrefix+tplID+":instantiate", buildInstantiateDTO("golden-svc"))
	if instRec.Code != http.StatusCreated {
		t.Fatalf("instantiate failed: %d %s", instRec.Code, instRec.Body.String())
	}
	assertGoldenInstantiateTree(t, sr.Ended())
	assertOriginErrorOnceAcrossREST(t, mux)
}

func assertGoldenInstantiateTree(t *testing.T, spans []sdktrace.ReadOnlySpan) {
	t.Helper()
	apiSpan := findEndedSpan(t, spans, "service_templates.api.instantiate")
	svcSpan := findEndedSpan(t, spans, "service_templates.service.instantiate")
	wfSpan := findEndedSpan(t, spans, "service-templates.workflow.prepare_instantiation")
	renSpan := findEndedSpan(t, spans, "renderer.service_templates.sandbox")
	polSpan := findEndedSpan(t, spans, "policy.service_templates.cel_evaluate")
	if svcSpan.Parent().SpanID() != apiSpan.SpanContext().SpanID() {
		t.Fatalf("OB-90: expected service parent %s, got %s", apiSpan.SpanContext().SpanID(), svcSpan.Parent().SpanID())
	}
	for _, child := range []sdktrace.ReadOnlySpan{wfSpan, renSpan, polSpan} {
		if child.Parent().SpanID() != svcSpan.SpanContext().SpanID() {
			t.Fatalf("OB-90: expected %s parent %s, got %s", child.Name(), svcSpan.SpanContext().SpanID(), child.Parent().SpanID())
		}
		assertReadOnlySpanLocation(t, child)
	}
}

func assertOriginErrorOnceAcrossREST(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	sr := setupSTSpanRecorder(t)
	badDTO := buildPublishDTO()
	badDTO.TagSignature = ""
	rec := doJSONReq(mux, http.MethodPost, contracts.RouteServiceTemplates, badDTO)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on unsigned template, got %d", rec.Code)
	}
	spans := sr.Ended()
	origin := findEndedSpan(t, spans, "service-templates.rules.publish_gates")
	svcSpan := findEndedSpan(t, spans, "service_templates.service.publish_template")
	apiSpan := findEndedSpan(t, spans, "service_templates.api.publish_template")
	if countSpanExceptions(origin) != 1 || countSpanExceptions(svcSpan) != 0 || countSpanExceptions(apiSpan) != 0 {
		t.Fatalf("OB-91: expected 1 exception on origin, 0 on ancestors (got origin=%d svc=%d api=%d)", countSpanExceptions(origin), countSpanExceptions(svcSpan), countSpanExceptions(apiSpan))
	}
	assertOriginFlagAttr(t, svcSpan, origin.SpanContext().SpanID().String())
	assertOriginFlagAttr(t, apiSpan, origin.SpanContext().SpanID().String())
}

func assertOriginFlagAttr(t *testing.T, sp sdktrace.ReadOnlySpan, wantOriginID string) {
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
