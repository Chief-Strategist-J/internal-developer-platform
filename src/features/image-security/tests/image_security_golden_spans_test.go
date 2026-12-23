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
	"context"

	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/features/image-security/internal/contracts"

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
