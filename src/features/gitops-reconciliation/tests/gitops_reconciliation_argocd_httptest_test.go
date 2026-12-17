package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/adapters"
	"internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/clients/resilience"
)

func newHTTPArgoAdapter(t *testing.T) *adapters.ArgoCDClientAdapter {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/api/v1/applications/")
		name = strings.TrimSuffix(name, "/sync")
		status := map[string]any{
			"sync":   map[string]any{"status": string(argocd.SyncPhaseSynced), "revision": "revision-synced"},
			"health": map[string]any{"status": string(argocd.HealthStatusHealthy)},
		}
		if r.Method == http.MethodPost {
			status["operationState"] = map[string]any{"phase": "Succeeded"}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"name": name}, "status": status})
	}))
	t.Cleanup(srv.Close)
	client := argocd.NewArgoCDClient(argocd.ArgoCDClientConfig{BaseURL: srv.URL, AuthToken: "test-token", Timeout: 5 * time.Second}, resilience.DefaultResilienceConfig())
	return adapters.NewLiveArgoCDClientAdapter(client)
}
