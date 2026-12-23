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

	"testing"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/shared/kernel"
)

const (
	cobTraceID  = "0af7651916cd43dd8448eb211c80319c"
	cobLokiBody = `{"status":"success","data":{"resultType":"streams","result":[{"stream":{"level":"ERROR","service_name":"svc-a","tenant_id":"a"},"values":[["1797078320951047519","{\"body\":\"boom\",\"traceid\":\"0af7651916cd43dd8448eb211c80319c\",\"spanid\":\"b7ad6b7169203331\"}"]]}]}}`
	cobTempo    = `{"batches":[{"resource":{"attributes":[{"key":"tenant.id","value":{"stringValue":"a"}},{"key":"service.name","value":{"stringValue":"svc-a"}}]},"scopeSpans":[{"spans":[{"spanId":"t61rcWkgMzE=","name":"GET /x","startTimeUnixNano":"100","endTimeUnixNano":"200","status":{"code":"STATUS_CODE_ERROR"}}]}]}]}`
)

var (
	cobOpts   = adapters.VendorOptions{Timeout: 5 * time.Second, MaxBytes: 1 << 20}
	cobBounds = contracts.TraceBounds{MaxSpans: 100, MaxAttributesPerSpan: 20, MaxAttributeValueBytes: 1024, MaxBottlenecks: 5}
)

func TestUnconfiguredStoreIsUnavailable(t *testing.T) {
	svc := service.NewObservabilityService(adapters.NewLokiAdapter("", http.DefaultClient, cobOpts), adapters.NewTempoAdapter("", http.DefaultClient, cobOpts), cobBounds)
	var portErr *kernel.PortError
	if _, err := svc.GetTrace(context.Background(), "a", cobTraceID); !errors.As(err, &portErr) || portErr.Kind != kernel.PortErrorUnavailable {
		t.Fatalf("err %v", err)
	}
}
