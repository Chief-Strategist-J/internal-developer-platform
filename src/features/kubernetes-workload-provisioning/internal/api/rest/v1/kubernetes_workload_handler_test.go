/*
Package handlers tests verify the HTTP REST endpoints for the Kubernetes Workload Provisioning API.
It tests command validation, header extraction, response envelope compliance, and error formatting.
*/
package restv1

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping database: %v", err)
	}
	return db
}

func uniqueName(base string) string {
	return fmt.Sprintf("%s-%x", base, time.Now().UnixNano())
}

func setupTestHandler(t *testing.T) *KubernetesWorkloadHandler {
	store := adapters.NewPostgresWorkloadRepositoryAdapter(openDatabase(t))
	k8sClient := adapters.NewLiveKubernetesClientAdapter(k8sclient.NewKubernetesClient(fake.NewSimpleClientset(), resilience.DefaultResilienceConfig()))
	svc := service.NewWorkloadProvisioningService(store, k8sClient)
	return NewKubernetesWorkloadHandler(svc)
}

func TestProvisionWorkloadHttpSuccess(t *testing.T) {
	handler := setupTestHandler(t)
	tenantID, idemKey := uniqueName("tenant-dev"), uniqueName("idemp-http")

	cmd := contracts.WorkloadProvisionCommand{
		ID:             uniqueName("wkld-http"),
		TenantID:       tenantID,
		ServiceID:      "billing-svc",
		Namespace:      "billing-dev",
		WorkloadName:   "billing-api",
		Image:          "gcr.io/bank/billing:v1.0.0",
		CPURequest:     "250m",
		CPULimit:       "1000m",
		MemoryRequest:  "256Mi",
		MemoryLimit:    "1Gi",
		Replicas:       2,
		IdempotencyKey: idemKey,
	}

	body, err := json.Marshal(cmd)
	if err != nil {
		t.Fatalf("failed to marshal request: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/workloads", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(constants.HeaderXTenantID, tenantID)
	req.Header.Set(constants.HeaderXIdempotencyKey, idemKey)
	req.Header.Set(constants.HeaderXRequestID, "req-123")

	rec := httptest.NewRecorder()
	middlewaretest.As(http.HandlerFunc(handler.ProvisionWorkload)).ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected HTTP 201 Created, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	var resp types.ApiResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response envelope: %v", err)
	}

	if !resp.Success {
		t.Errorf("expected success: true in envelope")
	}
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("expected statusCode: 201 in envelope")
	}
}

func TestProvisionWorkloadHttpMalformedPayload(t *testing.T) {
	handler := setupTestHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/workloads", bytes.NewReader([]byte("{invalid-json")))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	middlewaretest.As(http.HandlerFunc(handler.ProvisionWorkload)).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400 Bad Request, got %d", rec.Code)
	}

	var prob appErrors.ProblemDetails
	if err := json.NewDecoder(rec.Body).Decode(&prob); err != nil {
		t.Fatalf("failed to decode ProblemDetails: %v", err)
	}

	if prob.Status != http.StatusBadRequest {
		t.Errorf("expected status 400 in ProblemDetails, got %d", prob.Status)
	}
	if prob.Code != constants.ErrCodeValidationFailed {
		t.Errorf("expected validation failed error code, got %s", prob.Code)
	}
}

func TestGetWorkloadHttpSuccess(t *testing.T) {
	handler := setupTestHandler(t)
	tenantID, workloadID := uniqueName("tenant-dev"), uniqueName("wkld-get")

	cmd := contracts.WorkloadProvisionCommand{
		ID:             workloadID,
		TenantID:       tenantID,
		ServiceID:      "search-svc",
		Namespace:      "search-dev",
		WorkloadName:   "search-api",
		Image:          "gcr.io/bank/search:v1.0.0",
		Replicas:       1,
		IdempotencyKey: uniqueName("idemp-get"),
	}

	body, _ := json.Marshal(cmd)
	provReq := httptest.NewRequest(http.MethodPost, "/api/v1/workloads", bytes.NewReader(body))
	provRec := httptest.NewRecorder()
	middlewaretest.As(http.HandlerFunc(handler.ProvisionWorkload)).ServeHTTP(provRec, provReq)

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/workloads/"+workloadID, nil)
	getReq.Header.Set(constants.HeaderXTenantID, tenantID)
	getRec := httptest.NewRecorder()
	middlewaretest.As(http.HandlerFunc(handler.GetWorkload)).ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK, got %d", getRec.Code)
	}

	var resp types.ApiResponse
	if err := json.NewDecoder(getRec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !resp.Success {
		t.Errorf("expected success: true")
	}
}
