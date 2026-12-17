package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	coexTenant     = "tenant-coex"
	coexCredential = "coex-credential-ref"
	coexToken      = "coex-gke-token"
	coexProject    = "tenant-coex"
	coexOperation  = "operation-coex"
)

type coexGKEDouble struct {
	mu       sync.Mutex
	clusters []map[string]any
}

func (g *coexGKEDouble) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+coexToken {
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
		g.clusters = append(g.clusters, req.Cluster)
		_ = json.NewEncoder(w).Encode(map[string]any{"name": coexOperation, "status": "RUNNING"})
	case strings.Contains(r.URL.Path, "/operations/"):
		_ = json.NewEncoder(w).Encode(map[string]any{"name": coexOperation, "status": "DONE"})
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/clusters"):
		_ = json.NewEncoder(w).Encode(map[string]any{"clusters": g.clusters})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

type coexCredentials struct{}

func (coexCredentials) Store(context.Context, string, string, string) (string, error) {
	return coexCredential, nil
}

func (coexCredentials) Resolve(context.Context, string, string) (string, error) {
	return coexToken, nil
}

func seedCoexistenceGCPConnection(t *testing.T, db *sql.DB) string {
	t.Helper()
	srv := httptest.NewServer(&coexGKEDouble{})
	t.Cleanup(srv.Close)
	_, err := db.Exec(`INSERT INTO self_service_provisioning.gcp_connections
		(tenant_id, project_id, api_base_url, credential_ref, poll_interval_seconds, operation_timeout_seconds)
		VALUES ($1, $2, $3, $4, 1, 30)
		ON CONFLICT (tenant_id) DO UPDATE SET api_base_url = EXCLUDED.api_base_url`,
		coexTenant, coexProject, srv.URL, coexCredential)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM self_service_provisioning.gcp_connections WHERE tenant_id = $1", coexTenant)
	})
	return srv.URL
}
