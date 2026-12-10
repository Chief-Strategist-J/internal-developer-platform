/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IMAGE SECURITY GOLDEN SPAN-TREE TEST (OB-90, OB-91)

 1. Role:
    - Proves the actual D3 span tree emitted by the image-security feature matches the expected
    golden tree declared in the OB v4.0 contract (Part X.1).
    - Uses the OTel in-memory span exporter so no SDK is mocked and no network is needed.
    - Also proves every span carries code.function.name, code.file.path, code.line.number (OB-20).
    - Zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"context"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	restv1 "internal-developer-platform/src/features/image-security/internal/api/rest/v1"
	"internal-developer-platform/src/features/image-security/internal/contracts"
	"internal-developer-platform/src/features/image-security/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/image-security/internal/service"
)

func setupInMemoryTracer(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return sr
}

func spanNames(spans []sdktrace.ReadOnlySpan) []string {
	names := make([]string, 0, len(spans))
	for _, s := range spans {
		names = append(names, s.Name())
	}
	return names
}

func findSpan(spans []sdktrace.ReadOnlySpan, name string) (sdktrace.ReadOnlySpan, bool) {
	for _, s := range spans {
		if s.Name() == name {
			return s, true
		}
	}
	return nil, false
}

func assertCodeLocation(t *testing.T, span sdktrace.ReadOnlySpan) {
	t.Helper()
	attrs := map[string]string{}
	for _, a := range span.Attributes() {
		attrs[string(a.Key)] = a.Value.AsString()
	}
	if attrs["code.function.name"] == "" {
		t.Errorf("span %q missing code.function.name", span.Name())
	}
	if attrs["code.file.path"] == "" {
		t.Errorf("span %q missing code.file.path", span.Name())
	}
	if _, hasLine := attrs["code.line.number"]; !hasLine {
		for _, a := range span.Attributes() {
			if string(a.Key) == "code.line.number" {
				return
			}
		}
		t.Errorf("span %q missing code.line.number", span.Name())
	}
}

func TestGoldenSpanTree_AssessAdmission_HappyPath(t *testing.T) {
	sr := setupInMemoryTracer(t)

	svc := service.NewImageSecurityService(nil, nil)
	cmd := contracts.ImageScanCommand{
		TenantID:        "tenant-acme",
		ImageDigest:     "sha256:abc123def456abc123def456abc123def456abc123def456abc123def456abc1",
		Namespace:       "staging",
		ImageRepository: "gcr.io/project/app",
	}
	_, _ = svc.AssessImageAdmission(context.Background(), cmd)

	spans := sr.Ended()

	goldenSpans := []string{
		"image-security.schema.validate",
		"image-security.workflow.step.secrets_check",
		"image-security.workflow.step.sbom_guard",
		"image-security.workflow.step.slot_provenance",
		"image-security.workflow.step.cve_policy",
		"image-security.workflow.scan_dag",
		"image-security.service.assess_admission",
	}

	for _, expected := range goldenSpans {
		span, found := findSpan(spans, expected)
		if !found {
			t.Errorf("golden span %q not found in trace; got spans: %v", expected, spanNames(spans))
			continue
		}
		assertCodeLocation(t, span)
	}
}

func TestGoldenSpanTree_AssessAdmission_ValidationFail(t *testing.T) {
	sr := setupInMemoryTracer(t)

	svc := service.NewImageSecurityService(nil, nil)
	cmd := contracts.ImageScanCommand{
		TenantID:    "tenant-acme",
		ImageDigest: "not-a-sha256",
		Namespace:   "staging",
	}
	_, err := svc.AssessImageAdmission(context.Background(), cmd)
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	spans := sr.Ended()

	schemaSpan, found := findSpan(spans, "image-security.schema.validate")
	if !found {
		t.Fatalf("image-security.schema.validate span not found; got: %v", spanNames(spans))
	}

	hasValidationEvent := false
	for _, ev := range schemaSpan.Events() {
		if ev.Name == "validation.result" {
			hasValidationEvent = true
		}
	}
	if !hasValidationEvent {
		t.Errorf("schema span missing validation.result event")
	}

	assertCodeLocation(t, schemaSpan)
}

func TestGoldenSpanTree_WorkflowStepEvents(t *testing.T) {
	sr := setupInMemoryTracer(t)

	svc := service.NewImageSecurityService(nil, nil)
	cmd := contracts.ImageScanCommand{
		TenantID:        "tenant-acme",
		ImageDigest:     "sha256:abc123def456abc123def456abc123def456abc123def456abc123def456abc1",
		Namespace:       "prod",
		ImageRepository: "gcr.io/project/app",
		SBOM:            &contracts.SBOMAttestation{Format: "spdx", Signature: "sig-valid", SignerKeyID: "key-1"},
	}
	_, _ = svc.AssessImageAdmission(context.Background(), cmd)

	spans := sr.Ended()

	sbomSpan, found := findSpan(spans, "image-security.workflow.step.sbom_guard")
	if !found {
		t.Fatalf("sbom_guard step span not found; got: %v", spanNames(spans))
	}

	hasStepEvent := false
	for _, ev := range sbomSpan.Events() {
		if ev.Name == "workflow.step" {
			hasStepEvent = true
		}
	}
	if !hasStepEvent {
		t.Errorf("sbom_guard step span missing workflow.step event")
	}

	cveSpan, found := findSpan(spans, "image-security.workflow.step.cve_policy")
	if !found {
		t.Fatalf("cve_policy step span not found; got: %v", spanNames(spans))
	}

	hasRuleDecision := false
	for _, ev := range cveSpan.Events() {
		if ev.Name == "rule.decision" {
			hasRuleDecision = true
		}
	}
	if !hasRuleDecision {
		t.Errorf("cve_policy step span missing rule.decision event")
	}
}

func TestGoldenSpanTree_SecretsBlocked(t *testing.T) {
	sr := setupInMemoryTracer(t)

	svc := service.NewImageSecurityService(nil, nil)
	cmd := contracts.ImageScanCommand{
		TenantID:        "tenant-acme",
		ImageDigest:     "sha256:abc123def456abc123def456abc123def456abc123def456abc123def456abc1",
		Namespace:       "staging",
		ImageRepository: "gcr.io/project/app",
		SecretsFound: []contracts.EmbeddedSecretFinding{
			{RuleID: "SEC-001", Description: "API key", FilePath: "Dockerfile", SecretType: "api-key"},
		},
	}
	verdict, _ := svc.AssessImageAdmission(context.Background(), cmd)

	if verdict.Admitted {
		t.Fatal("expected image to be blocked due to secrets")
	}

	spans := sr.Ended()

	secretsSpan, found := findSpan(spans, "image-security.workflow.step.secrets_check")
	if !found {
		t.Fatalf("secrets_check step span not found; got: %v", spanNames(spans))
	}

	hasBlockedEvent := false
	for _, ev := range secretsSpan.Events() {
		if ev.Name == "workflow.step" {
			for _, a := range ev.Attributes {
				if string(a.Key) == "outcome" && strings.Contains(a.Value.AsString(), "blocked") {
					hasBlockedEvent = true
				}
			}
		}
	}
	if !hasBlockedEvent {
		t.Errorf("secrets_check span missing 'blocked' outcome event")
	}
}

func TestGoldenSpanTree_StateMachineEvents(t *testing.T) {
	sr := setupInMemoryTracer(t)

	svc := service.NewImageSecurityService(nil, nil)
	cmd := contracts.ImageScanCommand{
		TenantID:        "tenant-acme",
		ImageDigest:     "sha256:abc123def456abc123def456abc123def456abc123def456abc123def456abc1",
		Namespace:       "staging",
		ImageRepository: "gcr.io/project/app",
	}
	_, _ = svc.AssessImageAdmission(context.Background(), cmd)

	spans := sr.Ended()
	svcSpan, found := findSpan(spans, "image-security.service.assess_admission")
	if !found {
		t.Fatalf("service span not found; got: %v", spanNames(spans))
	}

	transitionCount := 0
	for _, ev := range svcSpan.Events() {
		if ev.Name == "state.transition" {
			transitionCount++
		}
	}
	if transitionCount < 2 {
		t.Errorf("expected at least 2 state.transition events on service span, got %d", transitionCount)
	}
}

func TestGoldenSpanTree_AllSpansHaveCodeLocation(t *testing.T) {
	sr := setupInMemoryTracer(t)

	svc := service.NewImageSecurityService(nil, nil)
	cmd := contracts.ImageScanCommand{
		TenantID:        "tenant-acme",
		ImageDigest:     "sha256:abc123def456abc123def456abc123def456abc123def456abc123def456abc1",
		Namespace:       "staging",
		ImageRepository: "gcr.io/project/app",
		Vulnerabilities: []contracts.VulnerabilityItem{
			{CVEID: "CVE-2024-0001", Severity: contracts.SeverityHigh, HasFix: true, PublishedDate: time.Now().Add(-60 * 24 * time.Hour)},
		},
	}
	_, _ = svc.AssessImageAdmission(context.Background(), cmd)

	for _, s := range sr.Ended() {
		assertCodeLocation(t, s)
	}
}

func TestGoldenSpanTree_HandlerToAdapter_ErrorOriginOnce(t *testing.T) {
	sr := setupInMemoryTracer(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	adapter := adapters.NewHTTPScannerAdapter(srv.URL, 2*time.Second)
	svc := service.NewImageSecurityService(adapter, nil)
	handler := restv1.NewImageSecurityHandler(svc)

	body := `{"tenantId":"tenant-acme","imageDigest":"sha256:abc123def456abc123def456abc123def456abc123def456abc123def456abc1","namespace":"staging","imageRepository":"gcr.io/project/app"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/image-security/scans", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	middlewaretest.As(http.HandlerFunc(handler.HandleAssessScan)).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 from failed scanner, got %d", rec.Code)
	}
	if rec.Header().Get("X-Trace-Id") == "" {
		t.Errorf("expected X-Trace-Id response header to be set")
	}

	spans := sr.Ended()
	for _, expected := range []string{
		"image-security.assess_admission.handler",
		"image-security.service.assess_admission",
		"image-security.schema.validate",
		"image-security.adapter.image-security-oci-scanner.scan_image",
		"attempt 1",
	} {
		span, ok := findSpan(spans, expected)
		if !ok {
			t.Errorf("expected span %q not found; got: %v", expected, spanNames(spans))
			continue
		}
		assertCodeLocation(t, span)
	}

	attemptSpan, ok := findSpan(spans, "attempt 1")
	if !ok {
		t.Fatalf("attempt 1 span missing")
	}
	if attemptSpan.Status().Code != codes.Error {
		t.Errorf("expected attempt 1 span status ERROR, got %v", attemptSpan.Status().Code)
	}
	attemptExceptions := 0
	for _, ev := range attemptSpan.Events() {
		if ev.Name == "exception" {
			attemptExceptions++
		}
	}
	if attemptExceptions != 1 {
		t.Errorf("expected 1 exception event on origin span attempt 1, got %d", attemptExceptions)
	}

	svcSpan, ok := findSpan(spans, "image-security.service.assess_admission")
	if !ok {
		t.Fatalf("service span missing")
	}
	if svcSpan.Status().Code != codes.Error {
		t.Errorf("expected service ancestor span status ERROR, got %v", svcSpan.Status().Code)
	}
	svcExceptions := 0
	for _, ev := range svcSpan.Events() {
		if ev.Name == "exception" {
			svcExceptions++
		}
	}
	if svcExceptions != 0 {
		t.Errorf("expected 0 duplicate exception events on ancestor service span, got %d", svcExceptions)
	}
}
