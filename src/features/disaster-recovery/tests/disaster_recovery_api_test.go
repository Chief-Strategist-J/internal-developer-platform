// Package tests provides HTTP API integration tests for Disaster Recovery Ingress endpoints.
//
// Architectural Blueprint:
// - Step 14 Tests: Tests complete HTTP REST control plane lifecycle:
//   - Plans: POST/GET /api/v1/dr/plans, :checkReadiness
//   - Incidents: :declare, :approve
//   - Failovers: POST /api/v1/dr/failovers, :approve, :abort
//   - Fencing: :fence, /epoch
//   - Failbacks: POST /api/v1/dr/failbacks
//   - Drills: POST /api/v1/dr/drills
//   - Restores: POST /api/v1/dr/restores
//   - Breakglass: POST /api/v1/dr/breakglass:activate
//
// - Zero inline comments inside function bodies.
package tests

import (
	"bytes"
	"encoding/json"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	restv1 "internal-developer-platform/src/features/disaster-recovery/internal/api/rest/v1"
	"internal-developer-platform/src/features/disaster-recovery/internal/contracts"
	"internal-developer-platform/src/features/disaster-recovery/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/disaster-recovery/internal/service"
	"internal-developer-platform/src/shared/constants"
	appErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

func TestDisasterRecoveryAPIRoutes(t *testing.T) {
	store := adapters.NewPostgresDRRepositoryAdapter(openDatabase(t))
	tenant := uniqueTenant()
	plan := unique("payment-api-dr")
	cloud := newDRCloudDouble()
	svc := service.NewDisasterRecoveryService(service.ServiceDeps{
		Store: store, DB: cloud, Traffic: cloud, Cluster: cloud, Secret: cloud, Probe: cloud,
	})
	h := restv1.NewDisasterRecoveryHandler(svc)
	router := restv1.NewDisasterRecoveryRouter(h, nil)

	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	planCmd := contracts.CreateDRPlanCommand{
		TenantID:         tenant,
		PlanName:         plan,
		IncidentTier:     "TIER_0",
		PrimaryRegion:    "us-central1",
		DRRegion:         "us-east4",
		Topology:         contracts.TopologyWarmStandby,
		TargetRTOSeconds: 300,
		TargetRPOSeconds: 0,
		DataStoreType:    contracts.DataStoreCloudSQL,
		SecretSyncSource: contracts.SecretSourceGoogleSecretManager,
		PrimaryClusterID: "gke-pri",
		DRClusterID:      "gke-sec",
		IdempotencyKey:   unique("idem-api"),
	}

	body, _ := json.Marshal(planCmd)
	req := httptest.NewRequest(http.MethodPost, constants.EndpointDRPlans, bytes.NewReader(body))
	req.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	req.Header.Set(constants.HeaderXTenantID, tenant)
	w := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on POST /api/v1/dr/plans, got %d: %s", w.Code, w.Body.String())
	}

	var resp types.ApiResponse
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if !resp.Success {
		t.Fatalf("expected success true, got false")
	}
	created, _ := resp.Data.(map[string]any)
	planID, _ := created["id"].(string)
	if planID == "" {
		t.Fatalf("expected created plan id in response, got %s", w.Body.String())
	}

	reqGet := httptest.NewRequest(http.MethodGet, constants.EndpointDRPlans, nil)
	reqGet.Header.Set(constants.HeaderXTenantID, tenant)
	wGet := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wGet, reqGet)

	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on GET /api/v1/dr/plans, got %d", wGet.Code)
	}

	reqCheck := httptest.NewRequest(http.MethodPost, constants.EndpointDRPlansPrefix+planID+":checkReadiness", nil)
	reqCheck.Header.Set(constants.HeaderXTenantID, tenant)
	wCheck := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wCheck, reqCheck)

	if wCheck.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on readiness check, got %d: %s", wCheck.Code, wCheck.Body.String())
	}

	fenceCmd := contracts.FenceDatasetCommand{
		TenantID:  tenant,
		DatasetID: planID,
		Authority: "DR_REPLICA",
		Actor:     "sre-lead",
	}
	fenceBody, _ := json.Marshal(fenceCmd)
	reqFence := httptest.NewRequest(http.MethodPost, constants.EndpointDRDatasetsPrefix+planID+":fence", bytes.NewReader(fenceBody))
	reqFence.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	reqFence.Header.Set(constants.HeaderXTenantID, tenant)
	wFence := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wFence, reqFence)

	if wFence.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on dataset fence, got %d: %s", wFence.Code, wFence.Body.String())
	}

	reqEpoch := httptest.NewRequest(http.MethodGet, constants.EndpointDRDatasetsPrefix+planID+"/epoch", nil)
	reqEpoch.Header.Set(constants.HeaderXTenantID, tenant)
	wEpoch := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wEpoch, reqEpoch)

	if wEpoch.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on dataset epoch, got %d: %s", wEpoch.Code, wEpoch.Body.String())
	}

	drillCmd := contracts.RunDrillCommand{
		TenantID:      tenant,
		PlanID:        planID,
		Scope:         "REGION",
		Initiator:     "dr-coordinator",
		SyntheticOnly: true,
	}
	drillBody, _ := json.Marshal(drillCmd)
	reqDrill := httptest.NewRequest(http.MethodPost, constants.EndpointDRDrills, bytes.NewReader(drillBody))
	reqDrill.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	reqDrill.Header.Set(constants.HeaderXTenantID, tenant)
	wDrill := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wDrill, reqDrill)

	if wDrill.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on drill execution, got %d: %s", wDrill.Code, wDrill.Body.String())
	}
	drillID := responseID(t, wDrill.Body.Bytes(), "id")
	evidenceID := responseID(t, wDrill.Body.Bytes(), "evidenceBundleId")

	restoreCmd := contracts.InitiateRestoreCommand{
		TenantID:       tenant,
		PlanID:         planID,
		BackupID:       "bkp-gke-001",
		TargetCluster:  "gke-dr-cluster",
		Namespace:      "payments",
		ConflictPolicy: "FAIL_ON_CONFLICT",
		Initiator:      "sre-lead",
	}
	restoreBody, _ := json.Marshal(restoreCmd)
	reqRestore := httptest.NewRequest(http.MethodPost, constants.EndpointDRRestores, bytes.NewReader(restoreBody))
	reqRestore.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	reqRestore.Header.Set(constants.HeaderXTenantID, tenant)
	wRestore := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wRestore, reqRestore)

	if wRestore.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted on restore, got %d: %s", wRestore.Code, wRestore.Body.String())
	}
	restoreID := responseID(t, wRestore.Body.Bytes(), "id")

	breakglassCmd := contracts.ActivateBreakglassCommand{
		TenantID:      tenant,
		Requester:     "operator-1",
		Approver:      "director-2",
		DurationMins:  60,
		Justification: "Emergency restore and key verification in DR region",
	}
	breakglassBody, _ := json.Marshal(breakglassCmd)
	reqBreak := httptest.NewRequest(http.MethodPost, constants.EndpointDRBreakglassActivate, bytes.NewReader(breakglassBody))
	reqBreak.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	reqBreak.Header.Set(constants.HeaderXTenantID, tenant)
	wBreak := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wBreak, reqBreak)

	if wBreak.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on breakglass activation, got %d: %s", wBreak.Code, wBreak.Body.String())
	}

	reqRPO := httptest.NewRequest(http.MethodGet, constants.EndpointDRPlansPrefix+planID+"/rpo", nil)
	reqRPO.Header.Set(constants.HeaderXTenantID, tenant)
	wRPO := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wRPO, reqRPO)

	if wRPO.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on GET plan RPO, got %d: %s", wRPO.Code, wRPO.Body.String())
	}

	var rpoResp types.ApiResponse
	_ = json.Unmarshal(wRPO.Body.Bytes(), &rpoResp)
	if !rpoResp.Success {
		t.Fatalf("expected success true on RPO response, got false")
	}

	reqGetDrill := httptest.NewRequest(http.MethodGet, constants.EndpointDRDrillsPrefix+drillID, nil)
	reqGetDrill.Header.Set(constants.HeaderXTenantID, tenant)
	wGetDrill := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wGetDrill, reqGetDrill)

	if wGetDrill.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on GET drill run, got %d: %s", wGetDrill.Code, wGetDrill.Body.String())
	}

	reqGetEvidence := httptest.NewRequest(http.MethodGet, constants.EndpointDREvidencePrefix+evidenceID, nil)
	reqGetEvidence.Header.Set(constants.HeaderXTenantID, tenant)
	wGetEvidence := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wGetEvidence, reqGetEvidence)

	if wGetEvidence.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on GET evidence bundle, got %d: %s", wGetEvidence.Code, wGetEvidence.Body.String())
	}

	reqGetRestore := httptest.NewRequest(http.MethodGet, constants.EndpointDRRestoresPrefix+restoreID, nil)
	reqGetRestore.Header.Set(constants.HeaderXTenantID, tenant)
	wGetRestore := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wGetRestore, reqGetRestore)

	if wGetRestore.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on GET restore op, got %d: %s", wGetRestore.Code, wGetRestore.Body.String())
	}
}

func TestDisasterRecoveryAPI_InvalidTenantAndErrorSanitization(t *testing.T) {
	pgStore := adapters.NewPostgresDRRepositoryAdapter(nil)
	cloud := newDRCloudDouble()
	svc := service.NewDisasterRecoveryService(service.ServiceDeps{
		Store: pgStore, DB: cloud, Traffic: cloud, Cluster: cloud, Secret: cloud, Probe: cloud,
	})
	h := restv1.NewDisasterRecoveryHandler(svc)
	router := restv1.NewDisasterRecoveryRouter(h, nil)

	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	reqEmpty := httptest.NewRequest(http.MethodGet, constants.EndpointDRPlans, nil)
	wEmpty := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wEmpty, reqEmpty)
	if wEmpty.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for empty tenant header, got %d: %s", wEmpty.Code, wEmpty.Body.String())
	}

	reqNilDB := httptest.NewRequest(http.MethodGet, constants.EndpointDRPlans, nil)
	reqNilDB.Header.Set(constants.HeaderXTenantID, "tenant-live")
	wNilDB := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(wNilDB, reqNilDB)
	if wNilDB.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 Internal Server Error for uninitialized DB, got %d", wNilDB.Code)
	}
	var errResp appErrors.ProblemDetails
	_ = json.Unmarshal(wNilDB.Body.Bytes(), &errResp)
	if errResp.Code != "INTERNAL_ERROR" || strings.Contains(strings.ToLower(errResp.Detail), "database") {
		t.Fatalf("expected sanitized 500 message, got %+v", errResp)
	}
}

// responseID returns data.<field> of a success envelope; later calls address the record by it.
func responseID(t *testing.T, body []byte, field string) string {
	t.Helper()
	var resp types.ApiResponse
	_ = json.Unmarshal(body, &resp)
	data, _ := resp.Data.(map[string]any)
	id, _ := data[field].(string)
	if id == "" {
		t.Fatalf("expected data.%s in response, got %s", field, body)
	}
	return id
}
