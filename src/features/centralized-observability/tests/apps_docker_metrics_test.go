/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY APPS & DOCKER METRICS TESTS (V.3 role 12)

 1. Role:
    - Verifies BuildModule kill-switch toggle (SetEnabled), fail-closed router behavior,
    Prometheus HTTP decoding for /apps/{appId}/{health,metrics,alerts}, Loki HTTP decoding
    for /apps/{appId}/logs, /docker/hosts/{hostId}/metrics validation, and query checks.
 2. Invariants:
    - Every function <= 28 total lines; <= 5 parameters; zero comments below package line.
    - Zero Fake/Mock/Stub/InMemory types; HTTP decoding tested against httptest.NewServer.
*/
package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"testing"
	"time"

	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	restv1 "internal-developer-platform/src/features/centralized-observability/internal/api/rest/v1"
	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

const (
	obsTestAppID  = "app_0123456789abcdef0123456789"
	obsTestHostID = "host_0123456789abcdef0123456789"
)

func serveObsBackend(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v1/query":
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"metric":{"environment":"staging"},"value":[1700000000,"1"]},{"metric":{"environment":"prod"},"value":[1700000000,"0"]}]}}`))
	case r.URL.Path == "/api/v1/query_range":
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"values":[[1700000000,"12.5"],[1700000060,"15.0"]]}]}}`))
	case r.URL.Path == "/api/v1/alerts":
		_, _ = w.Write([]byte(`{"status":"success","data":{"alerts":[{"labels":{"tenant_id":"tenant-obs","app_id":"` + obsTestAppID + `","environment":"prod","alertname":"HighLatency","severity":"critical"},"annotations":{"summary":"p99 > 500ms"},"state":"firing","activeAt":"2026-12-20T10:00:00Z"}]}}`))
	case r.URL.Path == "/loki/api/v1/query_range":
		ts := fmt.Sprintf("%d", time.Now().UTC().Add(-5*time.Minute).UnixNano())
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[{"stream":{"tenant_id":"tenant-obs","service_name":"` + obsTestAppID + `","level":"INFO"},"values":[["` + ts + `","{\"body\":\"started server\"}"]]}]}}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newAppObsTestMux(t *testing.T, promURL, lokiURL string) *http.ServeMux {
	t.Helper()
	lims := contracts.Limits{
		DefaultLookback:    time.Hour,
		MaxLookback:        24 * time.Hour,
		MaxSearchLength:    256,
		MaxServiceLength:   128,
		DefaultStepSeconds: 60,
		MaxStepSeconds:     86400,
		DefaultAppLogLimit: 50,
	}
	client := http.DefaultClient
	svc := service.NewObservabilityService(
		adapters.NewLokiAdapter(lokiURL, client, cobOpts),
		adapters.NewTempoAdapter(lokiURL, client, cobOpts),
		cobBounds,
	)
	prom := adapters.NewPrometheusAdapter(promURL, client, cobOpts)
	svc.ConfigureAppObservability(prom, nil, nil, lims)
	h := restv1.NewObservabilityHandler(svc, lims)
	mux := http.NewServeMux()
	registerAppObsRoutes(mux, h)
	return mux
}

func registerAppObsRoutes(mux *http.ServeMux, h *restv1.ObservabilityHandler) {
	mux.HandleFunc(constants.EndpointAppHealth, h.HandleGetAppHealth)
	mux.HandleFunc(constants.EndpointAppMetrics, h.HandleGetAppMetrics)
	mux.HandleFunc(constants.EndpointAppLogs, h.HandleGetAppLogs)
	mux.HandleFunc(constants.EndpointAppAlerts, h.HandleListAppAlerts)
	mux.HandleFunc(constants.EndpointDockerHostMetrics, h.HandleGetDockerHostMetrics)
}

func callObsMux(t *testing.T, mux http.Handler, tenant, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set(constants.HeaderXTenantID, tenant)
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

func decodeObsEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder, wantCode int) T {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("want %d, got %d: %s", wantCode, rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool `json:"success"`
		Data    T    `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || !env.Success {
		t.Fatalf("decode envelope failed: %v (%s)", err, rec.Body.String())
	}
	return env.Data
}

func newObsModuleConfig(baseURL string) centralizedobservability.Config {
	return centralizedobservability.Config{
		Enabled: false, LokiURL: baseURL, TempoURL: baseURL, PrometheusURL: baseURL,
		RequestTimeout: 5 * time.Second, MaxResponseBytes: 1 << 20,
		DefaultLookback: time.Hour, MaxLookback: 24 * time.Hour,
		MaxSearchLength: 256, MaxServiceLength: 128,
		MaxSpans: 100, MaxAttributesPerSpan: 20, MaxAttributeValueBytes: 1024, MaxBottlenecks: 5,
		DefaultStepSeconds: 60, MaxStepSeconds: 86400, DefaultAppLogLimit: 50,
	}
}
