/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY APPS & DOCKER METRICS TESTS (V.3 role 12)

 1. Role:
    - Verifies BuildModule kill-switch toggle (SetEnabled), fail-closed router behavior,
    Prometheus HTTP decoding for /apps/{appId}/{health,metrics,alerts}, Loki HTTP decoding
    for /apps/{appId}/logs, /docker/hosts/{hostId}/metrics validation, and query checks.
 2. Invariants:
    - Every function <= 28 total lines; <= 5 parameters; zero comments below package line.
*/
package tests

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"internal-developer-platform/src/app/apptest"
	"internal-developer-platform/src/shared/constants"
)

const (
	obsTestAppID  = "app_0123456789abcdef0123456789"
	obsTestHostID = "host_0123456789abcdef0123456789"
)

func callObsMux(t *testing.T, mux http.Handler, tenant, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set(constants.HeaderXTenantID, tenant)
	rec := httptest.NewRecorder()
	apptest.As(mux).ServeHTTP(rec, req)
	return rec
}
