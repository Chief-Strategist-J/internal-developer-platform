/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING GKE TEST SUPPORT (V.3 role 14)

 1. Role:
    - An httptest server standing in for the external GKE REST API, and the fail-closed checks of the tenant GKE adapter.
 2. Invariants:
    - The double stands in only for the external cloud API; every platform store in these tests is real Postgres.
*/
package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	gkeTestToken   = "gke-test-token"
	gkeTestProject = "gcp-test-project"
	gkeTestOp      = "operation-1"
)

type gkeDouble struct {
	mu       sync.Mutex
	clusters []map[string]any
}

func (g *gkeDouble) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+gkeTestToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/clusters"):
		var req struct {
			Cluster map[string]any `json:"cluster"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		req.Cluster["status"] = "RUNNING"
		req.Cluster["location"] = pathSegmentAfter(r.URL.Path, "locations")
		g.clusters = append(g.clusters, req.Cluster)
		_ = json.NewEncoder(w).Encode(map[string]any{"name": gkeTestOp, "status": "RUNNING"})
	case strings.Contains(r.URL.Path, "/operations/"):
		_ = json.NewEncoder(w).Encode(map[string]any{"name": gkeTestOp, "status": "DONE"})
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/clusters"):
		_ = json.NewEncoder(w).Encode(map[string]any{"clusters": g.clusters})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func pathSegmentAfter(path, marker string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == marker && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}

func newGKEAdapter(t *testing.T, resCfg resilience.ResilienceConfig) *adapters.GKEClusterClientAdapter {
	t.Helper()
	srv := httptest.NewServer(&gkeDouble{})
	t.Cleanup(srv.Close)
	return adapters.NewGKEClusterClientAdapter(cluster.NewGKEClusterClient(cluster.GKEConfig{
		BaseURL: srv.URL, AllowedBaseURLs: []string{srv.URL}, Token: gkeTestToken, ProjectID: gkeTestProject,
		PollInterval: time.Millisecond, OperationTimeout: 5 * time.Second,
	}, resCfg))
}

type refusingCredentials struct{}

func (refusingCredentials) Store(context.Context, string, string, string) (string, error) {
	return "", sharedErrors.NewDownstreamUnavailableError("credential store refused")
}

func (refusingCredentials) Resolve(context.Context, string, string) (string, error) {
	return "", sharedErrors.NewDownstreamUnavailableError("credential store refused")
}

func TestTenantGKEAdapter_NoConnectionFailsClosed(t *testing.T) {
	adapter := adapters.NewTenantGKEClusterAdapter(adapters.NewPostgresGCPConnectionAdapter(openDatabase(t)), refusingCredentials{}, resilience.DefaultResilienceConfig(), nil)
	tenant := "tenant-no-gcp-" + uniqueSuffix()
	ctx := db.WithScope(context.Background(), db.Scope{TenantID: tenant})

	_, err := adapter.ProvisionCluster(ctx, createTestClusterSpec("cluster-no-conn-"+uniqueSuffix()))
	require.Error(t, err)
	require.True(t, sharedErrors.IsDownstreamUnavailableError(err), "a tenant without a GCP connection must get the typed unavailable error")
}

func TestTenantGKEAdapter_RequiresTenantScope(t *testing.T) {
	adapter := adapters.NewTenantGKEClusterAdapter(adapters.NewPostgresGCPConnectionAdapter(openDatabase(t)), refusingCredentials{}, resilience.DefaultResilienceConfig(), nil)
	_, err := adapter.ProvisionCluster(context.Background(), createTestClusterSpec("cluster-no-scope-"+uniqueSuffix()))
	require.Error(t, err)
}
