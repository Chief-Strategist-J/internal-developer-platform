/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER SERVEMUX COEXISTENCE TEST (V.3 role 14)

 1. Role:
    - Verifies zero Go 1.22+ http.ServeMux route conflicts when mounting both SelfServiceProvisioningModule
    and WorkloadModule onto the same ServeMux, and verifies registered cluster bridging across modules.
 2. Invariants:
    - Zero panics on dual registration; /api/v1/clusters, /api/v1/clusters/posture, and /api/v1/clusters/{clusterId}
    all dispatch cleanly.
*/
package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/app/bridges"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type coexistenceAuthz struct{}

func (a *coexistenceAuthz) Check(context.Context, authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (a *coexistenceAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, _ authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	return &authz.SubjectContext{
		ID:          "u-coex",
		TenantID:    "tenant-coex",
		Permissions: []authz.Permission{{Resource: authz.ResourceAll, Action: authz.ActionAll}},
	}, nil
}

func (a *coexistenceAuthz) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }
func (a *coexistenceAuthz) VerifyDelegationScope(context.Context, bool, string, string) error {
	return nil
}

func TestClusterRoutes_ServeMuxCoexistenceAndBridge(t *testing.T) {
	cfg := &config.AppConfig{
		Kubernetes: config.KubernetesConfig{
			Endpoint: "https://127.0.0.1:6443",
			ClusterInfo: config.ClusterInfoConfig{
				Enabled: true, TimeoutSeconds: 5, MaxItems: 50, CacheTTLSeconds: 10, CacheMaxEntries: 32,
				EventMessageMaxLen: 200, LabelValueMaxLen: 63, TenantLabelKey: "idp.platform/tenant-id",
				AppNameLabelKey: "app.kubernetes.io/name", QuotaName: "idp-quota", PVCMaxGi: 10,
				ListConcurrency: 2, EventMaxPages: 2, MaxNamespaces: 5, DefaultQuotaPreset: "small",
			},
		},
	}
	rbacMW := middleware.NewRBACMiddleware(&coexistenceAuthz{})
	idempMW := middlewaretest.NewIdempotencyMiddleware()
	resCfg := resilience.DefaultResilienceConfig()

	db := openCoexistenceDB(t)
	gkeURL := seedCoexistenceGCPConnection(t, db)
	sspMod := selfserviceprovisioning.BuildModule(selfserviceprovisioning.ModuleDeps{
		DB: db, ResilienceCfg: resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
		GCPCredentials: coexCredentials{}, GCPAllowedAPIBaseURLs: []string{gkeURL},
	})
	wkMod := kubernetesworkloadprovisioning.BuildModule(kubernetesworkloadprovisioning.ModuleDeps{
		DB: db, Config: cfg, ResilienceCfg: resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
		ClusterCatalog: bridges.NewWorkloadClusterCatalogBridge(func() selfserviceprovisioning.ClusterCatalogBridgeProvider {
			return sspMod.ClusterCatalogProvider()
		}),
	})

	mux := http.NewServeMux()
	require.NotPanics(t, func() {
		sspMod.RegisterRoutes(mux)
		wkMod.RegisterRoutes(mux)
	})

	body, _ := json.Marshal(map[string]any{"clusterId": coexClusterID, "projectId": "tenant-coex", "location": "us-central1"})
	reqCreate := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(body))
	reqCreate.Header.Set("Content-Type", "application/json")
	reqCreate.Header.Set("Authorization", "Bearer tok")
	reqCreate.Header.Set("Idempotency-Key", "k-"+coexClusterID)
	recCreate := httptest.NewRecorder()
	mux.ServeHTTP(recCreate, reqCreate)
	require.Equal(t, http.StatusCreated, recCreate.Code, recCreate.Body.String())

	reqPosture := httptest.NewRequest(http.MethodGet, constants.EndpointClustersPosture+"?clusterId="+coexClusterID, nil)
	reqPosture.Header.Set("Authorization", "Bearer tok")
	recPosture := httptest.NewRecorder()
	mux.ServeHTTP(recPosture, reqPosture)
	require.Equal(t, http.StatusOK, recPosture.Code)

	reqDetail := httptest.NewRequest(http.MethodGet, "/api/v1/clusters/"+coexClusterID, nil)
	reqDetail.Header.Set("Authorization", "Bearer tok")
	recDetail := httptest.NewRecorder()
	mux.ServeHTTP(recDetail, reqDetail)
	require.Equal(t, http.StatusOK, recDetail.Code)
	require.Contains(t, recDetail.Body.String(), coexClusterID)
}

func coexistenceEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

var coexClusterID = "coex-gke-" + strconv.FormatInt(time.Now().UnixNano(), 36)

func openCoexistenceDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable connect_timeout=3",
		coexistenceEnv("DB_HOST", "127.0.0.1"), coexistenceEnv("DB_PORT", "5432"), coexistenceEnv("DB_USER", "postgres"),
		coexistenceEnv("DB_PASSWORD", "postgres_dev_password_123"), coexistenceEnv("DB_NAME", "idp_db"))
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Skipf("skipping cluster coexistence test: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		t.Skipf("skipping cluster coexistence test: database not reachable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DELETE FROM self_service_provisioning.registered_clusters WHERE cluster_id = $1", coexClusterID)
		_, _ = db.Exec("DELETE FROM self_service_provisioning.outbox WHERE aggregate_id = $1", coexClusterID)
		_ = db.Close()
	})
	return db
}
