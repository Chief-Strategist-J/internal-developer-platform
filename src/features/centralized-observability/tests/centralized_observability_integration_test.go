/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY HTTP TESTS (logs P0-02)

 1. Role:
    - Drives service and adapters over HTTP with response bodies captured from Loki 3.1.1 and Tempo 2.6.0.
 2. Invariants:
    - A tenant sees only its own spans; an unconfigured store fails as unavailable.
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
)

const (
	cobTraceID  = "0af7651916cd43dd8448eb211c80319c"
	cobLokiBody = `{"status":"success","data":{"resultType":"streams","result":[{"stream":{"level":"ERROR","service_name":"svc-a","tenant_id":"a"},"values":[["1797078320951047519","{\"body\":\"boom\",\"traceid\":\"0af7651916cd43dd8448eb211c80319c\",\"spanid\":\"b7ad6b7169203331\"}"]]}]}}`
	cobTempo    = `{"batches":[{"resource":{"attributes":[{"key":"tenant.id","value":{"stringValue":"a"}},{"key":"service.name","value":{"stringValue":"svc-a"}}]},"scopeSpans":[{"spans":[{"spanId":"t61rcWkgMzE=","name":"GET /x","startTimeUnixNano":"100","endTimeUnixNano":"200","status":{"code":"STATUS_CODE_ERROR"}}]}]}]}`
)

func cobStores(t *testing.T) *service.ObservabilityService {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/traces/") {
			_, _ = w.Write([]byte(cobTempo))
			return
		}
		if !strings.HasPrefix(r.URL.Query().Get("query"), `{tenant_id="a"`) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(cobLokiBody))
	}))
	t.Cleanup(server.Close)
	return service.NewObservabilityService(adapters.NewLokiAdapter(server.URL, server.Client()), adapters.NewTempoAdapter(server.URL, server.Client()))
}

func TestSearchLogs_DecodesStoredLine(t *testing.T) {
	q := contracts.LogQuery{TenantID: "a", From: time.Unix(0, 0), To: time.Now(), Limit: 10}
	got, err := cobStores(t).SearchLogs(context.Background(), q)
	if err != nil || len(got) != 1 || got[0].Line != "boom" || got[0].TraceID != cobTraceID || got[0].Level != "ERROR" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestGetTrace_OtherTenantSeesNotFound(t *testing.T) {
	svc := cobStores(t)
	got, err := svc.GetTrace(context.Background(), "a", cobTraceID)
	if err != nil || len(got.Spans) != 1 || got.Spans[0].SpanID != "b7ad6b7169203331" || !got.Spans[0].Failed {
		t.Fatalf("got %+v err %v", got, err)
	}
	if _, err := svc.GetTrace(context.Background(), "b", cobTraceID); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("tenant b: %v", err)
	}
}

func TestUnconfiguredStoreIsUnavailable(t *testing.T) {
	svc := service.NewObservabilityService(adapters.NewLokiAdapter("", http.DefaultClient), adapters.NewTempoAdapter("", http.DefaultClient))
	if _, err := svc.GetTrace(context.Background(), "a", cobTraceID); !errors.Is(err, contracts.ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
}
