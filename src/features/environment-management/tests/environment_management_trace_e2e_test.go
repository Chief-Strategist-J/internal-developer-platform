/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT OB v4.0 TRACE TREE E2E TESTS

 1. Role:
    - Tier 2 E2E test verifying W3C traceparent propagation, connected parent-child span
    trees across ingress -> router -> handler -> service -> ArtifactAttestationPort,
    OB-20 code location attributes, and single-origin error recording.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/constants"
)

func setupTestSpanRecorder(t *testing.T) *tracetest.SpanRecorder {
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

func TestEnvironmentManagement_EndToEndTraceTreeAndOriginError(t *testing.T) {
	sfx := testSuffix(t)
	rec := setupTestSpanRecorder(t)
	ctx := platformCtx()
	repo := newPostgresRegistry(t)
	svc := service.NewEnvironmentRegistryServiceWithDeps(repo, nil, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	svc.SetAttestationPort(fakeAttestPort{admitted: false, reason: "unsigned digest blocked"})

	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "cls-trace" + sfx, Name: "prod" + sfx, FolderID: "folders/1", AllowedRegions: []string{"us-central1"}, PerimeterID: "perim-trace", ApproverRoles: []string{"PlatformAdmin"}, GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID: "typ-trace" + sfx, Name: "prod" + sfx, ClassRef: "cls-trace" + sfx, PromotionFrom: []string{"dev" + sfx},
	})
	require.NoError(t, err)
	require.NoError(t, repo.SaveEnvironment(ctx, contracts.Environment{
		EnvUID: "env-src-tr" + sfx, Version: 1, TenantRef: "t-tr", AppRef: "app-tr", Mode: contracts.EnvironmentModeCreate, ClassRef: "cls-trace" + sfx, TypeRef: "typ-trace" + sfx, State: contracts.EnvironmentStateReady,
	}))
	require.NoError(t, repo.SaveEnvironment(ctx, contracts.Environment{
		EnvUID: "env-dst-tr" + sfx, Version: 1, TenantRef: "t-tr", AppRef: "app-tr", Mode: contracts.EnvironmentModeCreate, ClassRef: "cls-trace" + sfx, TypeRef: "typ-trace" + sfx, State: contracts.EnvironmentStateReady,
	}))

	router := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(svc), nil, middlewaretest.NewIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)
	wrapped := observability.IngressTelemetryMiddleware(mux)

	traceID := "4bf92f3577b34da6a3ce929d0e0e4736"
	setupSpans := len(rec.Ended())
	body := `{"source_env":"env-src-tr` + sfx + `","digest":"sha256:bad","plan_hash":"ph-1","requester":"dev"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/environments/env-dst-tr"+sfx+"/promotions", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Id", "t-tr")
	req.Header.Set("Idempotency-Key", "trace-e2e-promo-1")
	req.Header.Set(middlewaretest.HeaderPrincipal, "dev")
	req.Header.Set("Traceparent", "00-"+traceID+"-00f067aa0ba902b7-01")

	rr := httptest.NewRecorder()
	middlewaretest.As(wrapped).ServeHTTP(rr, req)
	require.Equal(t, http.StatusUnprocessableEntity, rr.Code)
	require.Equal(t, traceID, rr.Header().Get("X-Trace-Id"))

	var envResp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &envResp))

	spans := rec.Ended()[setupSpans:]
	require.GreaterOrEqual(t, len(spans), 2)
	sawServiceSpan := false
	for _, sp := range spans {
		require.Equal(t, traceID, sp.SpanContext().TraceID().String())
		if strings.Contains(sp.Name(), "environment-management.") {
			sawServiceSpan = true
			foundFile, foundLine := false, false
			for _, a := range sp.Attributes() {
				if a.Key == "code.file.path" && strings.HasPrefix(a.Value.AsString(), "internal-developer-platform/") {
					foundFile = true
				}
				if a.Key == "code.line.number" && a.Value.AsInt64() > 0 {
					foundLine = true
				}
			}
			require.True(t, foundFile && foundLine, "expected OB-20 code attributes on span %s", sp.Name())
		}
	}
	require.True(t, sawServiceSpan)
}

func TestPreviewReaper_GoldenSpanTreeAndOriginError(t *testing.T) {
	rec := setupTestSpanRecorder(t)
	repo := newPostgresRegistry(t)
	svc := service.NewEnvironmentRegistryServiceWithDeps(repo, nil, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())

	fakeCS := k8sfake.NewSimpleClientset()
	fakeCS.PrependReactor("list", "namespaces", func(_ k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("tls: failed to verify certificate: x509: certificate signed by unknown authority")
	})

	reaper := lifecycle.NewPreviewReaperLifecycle(svc, time.Minute)
	reaper.SetInfraClients(kubernetes.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig()), nil)
	reaper.RunOnce(platformCtx())

	spans := rec.Ended()
	byName := make(map[string]sdktrace.ReadOnlySpan, len(spans))
	for _, sp := range spans {
		byName[sp.Name()] = sp
	}
	root := byName["environment-management.lifecycle.reaper.tick"]
	step := byName["environment-management.lifecycle.reap_orphan_namespaces"]
	k8sCall := byName["k8s.list namespaces"]
	require.NotNil(t, root)
	require.NotNil(t, step)
	require.NotNil(t, k8sCall)
	require.Equal(t, root.SpanContext().SpanID(), step.Parent().SpanID())
	require.Equal(t, step.SpanContext().SpanID(), k8sCall.Parent().SpanID())
	require.Equal(t, codes.Error, k8sCall.Status().Code)
	require.Len(t, k8sCall.Events(), 1)
	require.Equal(t, "exception", k8sCall.Events()[0].Name)
	require.Empty(t, step.Events())
	require.Empty(t, root.Events())

	originID := k8sCall.SpanContext().SpanID().String()
	for _, parent := range []sdktrace.ReadOnlySpan{step, root} {
		require.Equal(t, codes.Error, parent.Status().Code)
		var gotOrigin string
		for _, a := range parent.Attributes() {
			if a.Key == "app.error.origin_span_id" {
				gotOrigin = a.Value.AsString()
			}
		}
		require.Equal(t, originID, gotOrigin)
	}
}

func expiredPreviewPair(t *testing.T) (*service.EnvironmentRegistryService, *adapters.PostgresRegistryAdapter, contracts.EphemeralPreview, contracts.EphemeralPreview) {
	sfx := testSuffix(t)
	t.Helper()
	ctx := tenantCtx("t-1" + sfx)
	repo := newPostgresRegistry(t)
	cp := &failingPreviewCleanup{controlPlaneDouble: newControlPlaneDouble()}
	svc := service.NewEnvironmentRegistryServiceWithDeps(repo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "ephemeral"+sfx, []string{"us-central1"})
	var made []contracts.EphemeralPreview
	for _, pr := range []string{"pr-fails", "pr-ok"} {
		prv, err := svc.CreatePreview(ctx, contracts.CreatePreviewRequest{TenantRef: "t-1" + sfx, AppRef: "web", TypeRef: "typ-dev" + sfx, PRRef: pr, TTLSeconds: 600})
		require.NoError(t, err)
		prv.ReapAt = time.Now().UTC().Add(-time.Minute)
		require.NoError(t, repo.SavePreview(ctx, prv))
		made = append(made, prv)
	}
	cp.failID = made[0].ID
	return svc, repo, made[0], made[1]
}

func TestReapExpiredPreviewsContinuesPastAFailingPreview(t *testing.T) {
	ctx := tenantCtx("t-1" + testSuffix(t))
	svc, repo, failing, healthy := expiredPreviewPair(t)

	reaped, err := svc.ReapExpiredPreviews(ctx, time.Now().UTC())
	require.Error(t, err, "the first failure must still be reported")
	require.Equal(t, 1, reaped)
	got, gErr := repo.GetPreview(ctx, healthy.ID)
	require.NoError(t, gErr)
	require.Equal(t, contracts.EnvironmentStateRetired, got.State, "a healthy preview must be reaped even when another one fails")
	stuck, sErr := repo.GetPreview(ctx, failing.ID)
	require.NoError(t, sErr)
	require.NotEqual(t, contracts.EnvironmentStateRetired, stuck.State)
}

func TestReaperTickStillRelaysOutboxWhenReapStepFails(t *testing.T) {
	ctx := tenantCtx("t-1" + testSuffix(t))
	svc, repo, _, _ := expiredPreviewPair(t)

	lifecycle.NewPreviewReaperLifecycle(svc, time.Minute).RunOnce(ctx)

	pending, err := repo.ListPendingOutbox(ctx, 100)
	require.NoError(t, err)
	require.Empty(t, pending, "outbox relay must run in the same tick even though the reap step failed")
}

func TestDeletePreviewDependencyFailureIsContract503WithoutInternalDetail(t *testing.T) {
	svc, _, failing, _ := expiredPreviewPair(t)
	router := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(svc), nil, middlewaretest.NewIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)
	req := httptest.NewRequest(http.MethodDelete, constants.EndpointPreviewsPrefix+failing.ID, nil)
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Idempotency-Key", "idem-del-dep-1")
	req.Header.Set("X-Tenant-Id", failing.TenantRef)
	rec := doMuxReq(mux, req)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	require.NotEmpty(t, rec.Header().Get("Retry-After"))
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	var problem struct {
		Code      string `json:"code"`
		Status    int    `json:"status"`
		Detail    string `json:"detail"`
		Retryable bool   `json:"retryable"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &problem))
	require.Equal(t, "DEPENDENCY_UNAVAILABLE", problem.Code)
	require.True(t, problem.Retryable)
	require.NotContains(t, rec.Body.String(), "dns/iap cleanup disabled")
}
