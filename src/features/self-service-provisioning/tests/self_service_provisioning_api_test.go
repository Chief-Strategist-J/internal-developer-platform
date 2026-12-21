/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING API TESTS (V.3 role 14)

 1. Role:
    - Verifies cluster provisioning, posture validation, workload identity manifests, and ledger reconciliation endpoints.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	restv1 "internal-developer-platform/src/features/self-service-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/machines"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/self-service-provisioning/internal/domain/workflows"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/self-service-provisioning/internal/service"
	"k8s.io/client-go/kubernetes/fake"

	"internal-developer-platform/src/infra/clients/cloudresource"
	"internal-developer-platform/src/infra/clients/cluster"
	"internal-developer-platform/src/infra/clients/resilience"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/types"
)

func createTestClusterSpec(id string) cluster.GKEClusterSpec {
	return cluster.GKEClusterSpec{
		ClusterID:      id,
		ProjectID:      "gov-cloud-prod",
		Location:       "us-central1",
		ReleaseChannel: cluster.ReleaseChannelRegular,
		WorkloadPool:   "gov-cloud-prod" + cluster.WorkloadPoolSuffix,
		PrivateCluster: cluster.PrivateClusterConfig{
			EnablePrivateNodes:    true,
			EnablePrivateEndpoint: true,
			MasterIPv4CIDRBlock:   "172.16.0.0/28",
		},
		ShieldedNodes: cluster.ShieldedNodesConfig{
			Enabled:             true,
			SecureBoot:          true,
			IntegrityMonitoring: true,
		},
		DatabaseEncryption: cluster.DatabaseEncryptionConfig{
			State:   cluster.DatabaseEncryptionStateEncrypted,
			KeyName: "projects/gov-cloud-prod/locations/us-central1/keyRings/ring/cryptoKeys/key",
		},
		BinaryAuthorization: cluster.BinaryAuthorizationConfig{
			EvaluationMode: cluster.BinaryAuthModeEnforce,
		},
		BackupAgentEnabled:   true,
		CloudServiceMeshMode: cluster.MeshModeManaged,
		DataAccessLogsActive: true,
	}
}

func newTestHandler(t *testing.T) *restv1.SelfServiceProvisioningHandler {
	resCfg := resilience.DefaultResilienceConfig()
	clAdapter := newGKEAdapter(t, resCfg)
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(resCfg, fake.NewSimpleClientset()))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	return restv1.NewSelfServiceProvisioningHandler(svc)
}

func TestSelfServiceCluster_ProvisionAndValidatePosture(t *testing.T) {
	handler := newTestHandler(t)
	spec := createTestClusterSpec("cluster-test-01")
	body, _ := json.Marshal(spec)

	provReq := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(body))
	provRec := httptest.NewRecorder()
	handler.ProvisionCluster(provRec, provReq)

	if provRec.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got: %d", provRec.Code)
	}

	postureReq := httptest.NewRequest(http.MethodGet, constants.EndpointClustersPosture+"?clusterId=cluster-test-01", nil)
	postureRec := httptest.NewRecorder()
	handler.ValidatePosture(postureRec, postureReq)

	if postureRec.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK, got: %d", postureRec.Code)
	}

	var resp types.ApiResponse
	if err := json.NewDecoder(postureRec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if !resp.Success {
		t.Fatalf("expected success response")
	}
}

func TestSelfServiceCloudResource_ReconcileLedger(t *testing.T) {
	handler := newTestHandler(t)
	spec := cloudresource.WorkloadIdentityBindingSpec{
		GSAEmail:     "app@gov-cloud.iam.gserviceaccount.com",
		KSAName:      "app-sa",
		Namespace:    "app-ns",
		ProjectID:    "gov-cloud",
		RoleBindings: []string{"roles/storage.objectViewer"},
		Metadata: cloudresource.ResourceMetadata{
			RequestID:   "req-1",
			Owner:       "team@gov.io",
			CostCenter:  "CC-1",
			WorkloadID:  "app-workload",
			Environment: "production",
		},
	}
	body, _ := json.Marshal(spec)

	provReq := httptest.NewRequest(http.MethodPost, constants.EndpointCloudResources, bytes.NewReader(body))
	provRec := httptest.NewRecorder()
	handler.ProvisionResource(provRec, provReq)

	if provRec.Code != http.StatusCreated {
		t.Fatalf("expected status 201 Created, got: %d", provRec.Code)
	}

	reconBody, _ := json.Marshal(map[string][]string{
		"activeWorkloadIds": {"other-workload"},
	})
	reconReq := httptest.NewRequest(http.MethodPost, constants.EndpointCloudResourcesReconcile, bytes.NewReader(reconBody))
	reconRec := httptest.NewRecorder()
	handler.ReconcileLedger(reconRec, reconReq)

	if reconRec.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK, got: %d", reconRec.Code)
	}

	var resp types.ApiResponse
	if err := json.NewDecoder(reconRec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if !resp.Success {
		t.Fatalf("expected success response")
	}
}

func TestSelfServiceProvisioning_ErrorPathsLedgerAndMultiSpanTracing(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), sdktrace.WithSampler(sdktrace.AlwaysSample()))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer func() {
		otel.SetTracerProvider(prev)
		_ = tp.Shutdown(context.Background())
	}()

	resCfg := resilience.DefaultResilienceConfig()
	clAdapter := newGKEAdapter(t, resCfg)
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(resCfg, fake.NewSimpleClientset()))
	ledger := adapters.NewPostgresProvisioningLedgerAdapter(openDatabase(t))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	svc.SetLedgerPort(ledger)
	handler := restv1.NewSelfServiceProvisioningHandler(svc)

	suffix := uniqueSuffix()
	tenantID := "tenant-ssp-trace-" + suffix
	clusterID := "cluster-traced-" + suffix
	spec := createTestClusterSpec(clusterID)
	body, _ := json.Marshal(spec)
	provReq := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(body))
	provReq.Header.Set("X-Tenant-Id", tenantID)
	provRec := httptest.NewRecorder()
	handler.ProvisionCluster(provRec, provReq)
	if provRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", provRec.Code)
	}

	intents, listErr := ledger.ListIntents(context.Background(), tenantID, 50)
	if listErr != nil {
		t.Fatalf("ListIntents failed: %v", listErr)
	}
	if len(intents) != 1 {
		t.Fatalf("expected 1 INV-01 intent recorded in ledger, got %d", len(intents))
	}
	for _, it := range intents {
		if it.Status != "READY" || it.OutcomeID != clusterID {
			t.Fatalf("expected READY intent with outcome cluster-traced-01, got status=%s outcome=%s", it.Status, it.OutcomeID)
		}
	}

	notFoundReq := httptest.NewRequest(http.MethodGet, constants.EndpointClusters+"?clusterId=missing-cluster", nil)
	notFoundReq.Header.Set("X-Tenant-Id", tenantID)
	notFoundRec := httptest.NewRecorder()
	handler.GetCluster(notFoundRec, notFoundReq)
	if notFoundRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found, got %d", notFoundRec.Code)
	}

	badReq := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewBufferString(`{"invalid_json"`))
	badRec := httptest.NewRecorder()
	handler.ProvisionCluster(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request, got %d", badRec.Code)
	}

	spans := exporter.GetSpans()
	seen := map[string]bool{
		"self_service.cluster.provision":              false,
		"self_service.service.provision_cluster":      false,
		"self_service.ledger.postgres.record_intent":  false,
		"self_service.client.gke.provision_cluster":   false,
		"self_service.ledger.postgres.record_outcome": false,
		"self_service.cluster.get":                    false,
		"self_service.service.get_cluster":            false,
		"self_service.client.gke.get_cluster":         false,
	}
	errorSeen := map[string]bool{
		"self_service.cluster.provision": false,
	}
	notFoundSpans := map[string]bool{
		"self_service.cluster.get":            true,
		"self_service.service.get_cluster":    true,
		"self_service.client.gke.get_cluster": true,
	}
	for _, sp := range spans {
		if _, ok := seen[sp.Name]; ok {
			seen[sp.Name] = true
		}
		if _, ok := errorSeen[sp.Name]; ok && sp.Status.Code == codes.Error {
			errorSeen[sp.Name] = true
		}
		if notFoundSpans[sp.Name] && sp.Status.Code == codes.Error {
			t.Errorf("expected 404 span %s not to be marked with codes.Error", sp.Name)
		}
	}
	for name, ok := range seen {
		if !ok {
			t.Errorf("expected span %s to be emitted", name)
		}
	}
	for name, ok := range errorSeen {
		if !ok {
			t.Errorf("expected error span %s to be marked with codes.Error", name)
		}
	}
}

func TestSelfService_INV01_IntentFailureAbortsBeforeEffect(t *testing.T) {
	resCfg := resilience.DefaultResilienceConfig()
	clAdapter := newGKEAdapter(t, resCfg)
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(resCfg, fake.NewSimpleClientset()))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	svc.SetLedgerPort(adapters.NewPostgresProvisioningLedgerAdapter(closedDatabase(t)))

	clusterID := "cluster-inv01-abort-" + uniqueSuffix()
	_, err := svc.ProvisionCluster(context.Background(), createTestClusterSpec(clusterID))
	if err == nil {
		t.Fatal("expected ProvisionCluster to fail when intent persistence fails")
	}
	if _, getErr := svc.GetCluster(context.Background(), clusterID); getErr == nil {
		t.Fatal("expected cluster not to be created when intent persistence failed")
	}
}

func TestSelfService_INV03_StaleAttemptFenced(t *testing.T) {
	ledger := adapters.NewPostgresProvisioningLedgerAdapter(openDatabase(t))
	suffix := uniqueSuffix()
	fenceTenant := "tenant-fence-" + suffix
	fenceCtx := infradb.WithTenantScope(context.Background(), fenceTenant)
	intentID := "intent-fence-" + suffix
	targetID := "cluster-fence-" + suffix
	err := ledger.RecordIntent(fenceCtx, contracts.ProvisioningIntent{
		ID:           intentID,
		PublicID:     fmt.Sprintf("sspi_%026x", time.Now().UnixNano()),
		TenantID:     fenceTenant,
		ResourceKind: "CLUSTER",
		TargetID:     targetID,
		Attempt:      2,
		Status:       "PENDING",
	})
	if err != nil {
		t.Fatalf("unexpected RecordIntent error: %v", err)
	}
	staleErr := ledger.RecordOutcome(fenceCtx, contracts.OutcomeRecordSpec{IntentID: intentID, Attempt: 1, Status: "READY", OutcomeID: targetID})
	if !errors.IsConflictError(staleErr) {
		t.Fatalf("expected conflict error for stale attempt 1, got: %v", staleErr)
	}
	if okErr := ledger.RecordOutcome(fenceCtx, contracts.OutcomeRecordSpec{IntentID: intentID, Attempt: 2, Status: "READY", OutcomeID: targetID}); okErr != nil {
		t.Fatalf("expected attempt 2 to succeed, got: %v", okErr)
	}
}

func TestSelfService_EC02_IdempotencyReplayAndMismatch(t *testing.T) {
	handler := newTestHandler(t)
	idempMW := middlewaretest.NewIdempotencyMiddleware()
	router := restv1.NewSelfServiceProvisioningRouter(handler, nil, idempMW)
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	spec1 := createTestClusterSpec("cluster-ec02-01")
	body1, _ := json.Marshal(spec1)

	req1 := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(body1))
	req1.Header.Set("X-Tenant-Id", "tenant-ec02")
	req1.Header.Set("X-User-Id", "user-ec02")
	req1.Header.Set("Idempotency-Key", "idem-key-01")
	rec1 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on first submit, got %d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(body1))
	req2.Header.Set("X-Tenant-Id", "tenant-ec02")
	req2.Header.Set("X-User-Id", "user-ec02")
	req2.Header.Set("Idempotency-Key", "idem-key-01")
	rec2 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on idempotent replay, got %d", rec2.Code)
	}
	if rec2.Body.String() != rec1.Body.String() {
		t.Fatalf("expected replayed body to match original response")
	}

	spec2 := createTestClusterSpec("cluster-ec02-02")
	body2, _ := json.Marshal(spec2)
	req3 := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(body2))
	req3.Header.Set("X-Tenant-Id", "tenant-ec02")
	req3.Header.Set("X-User-Id", "user-ec02")
	req3.Header.Set("Idempotency-Key", "idem-key-01")
	rec3 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 Unprocessable Entity on payload mismatch, got %d", rec3.Code)
	}
}

func TestSelfService_EC03_NameRaceReturns409Conflict(t *testing.T) {
	resCfg := resilience.DefaultResilienceConfig()
	clAdapter := newGKEAdapter(t, resCfg)
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(resCfg, fake.NewSimpleClientset()))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	svc.SetReservationPort(adapters.NewPostgresProvisioningReservationAdapter(openDatabase(t)))
	handler := restv1.NewSelfServiceProvisioningHandler(svc)

	suffix := uniqueSuffix()
	specA := createTestClusterSpec("Cluster-Race-" + suffix)
	bodyA, _ := json.Marshal(specA)
	reqA := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(bodyA))
	reqA.Header.Set("X-Tenant-Id", "tenant-alpha-"+suffix)
	recA := httptest.NewRecorder()
	handler.ProvisionCluster(recA, reqA)
	if recA.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created for first tenant, got %d", recA.Code)
	}

	specB := createTestClusterSpec("  cluster-race-" + suffix + "  ")
	bodyB, _ := json.Marshal(specB)
	reqB := httptest.NewRequest(http.MethodPost, constants.EndpointClusters, bytes.NewReader(bodyB))
	reqB.Header.Set("X-Tenant-Id", "tenant-beta-"+suffix)
	recB := httptest.NewRecorder()
	handler.ProvisionCluster(recB, reqB)
	if recB.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for second tenant racing normalized name, got %d", recB.Code)
	}
}

func TestSelfService_INV04_INV05_INV15_CapacityAndIPCeilings(t *testing.T) {
	resAdapter := adapters.NewPostgresProvisioningReservationAdapter(openDatabase(t))
	suffix := uniqueSuffix()
	cappedTenant := "tenant-capped-" + suffix
	if err := resAdapter.SetTenantCeiling(context.Background(), contracts.TenantCapacityCeiling{
		TenantID:            cappedTenant,
		MaxQuotaUnits:       1,
		MaxIPCIDRBlocks:     1,
		MaxClusterIPUtilPct: 80,
	}); err != nil {
		t.Fatalf("unexpected SetTenantCeiling error: %v", err)
	}

	resCfg := resilience.DefaultResilienceConfig()
	clAdapter := newGKEAdapter(t, resCfg)
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(resCfg, fake.NewSimpleClientset()))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	svc.SetReservationPort(resAdapter)

	_, err := svc.ProvisionCluster(context.Background(), func() contracts.ClusterSpec {
		s := createTestClusterSpec("cluster-cap-01-" + suffix)
		s.ProjectID = cappedTenant
		return s
	}())
	if err != nil {
		t.Fatalf("expected first cluster within ceiling to succeed, got: %v", err)
	}

	_, secondErr := svc.ProvisionCluster(context.Background(), func() contracts.ClusterSpec {
		s := createTestClusterSpec("cluster-cap-02-" + suffix)
		s.ProjectID = cappedTenant
		return s
	}())
	if !errors.IsConflictError(secondErr) {
		t.Fatalf("expected conflict error when exceeding tenant ceiling, got: %v", secondErr)
	}
	if _, getErr := svc.GetCluster(context.Background(), "cluster-cap-02-"+suffix); getErr == nil {
		t.Fatal("expected cluster-cap-02 not to be provisioned after reservation rejection")
	}

	_, ipErr := resAdapter.Reserve(context.Background(), contracts.ReservationRequest{
		TenantID:         "tenant-other-" + suffix,
		ResourceKind:     "CLUSTER",
		RawName:          "cluster-ip-full-" + suffix,
		QuotaUnits:       1,
		IPCIDRBlocks:     1,
		ClusterIPUtilPct: 85,
	})
	if !errors.IsConflictError(ipErr) {
		t.Fatalf("expected conflict error when cluster IP util exceeds 80%%, got: %v", ipErr)
	}
}

func TestSelfService_INV09_INV10_EC09_ApprovalAndPlanPinning(t *testing.T) {
	appAdapter := adapters.NewPostgresProvisioningApprovalAdapter(openDatabase(t))
	suffix := uniqueSuffix()
	pinTenant := "tenant-pin-" + suffix
	pinName := "cluster-pin-" + suffix
	plan := contracts.PinnedPlan{
		TemplateSHA:    "tpl-sha-v1",
		PolicySHA:      "pol-sha-v1",
		Sizing:         "medium",
		NormalizedName: pinName,
	}
	planHash := rules.ComputePlanHash(plan)

	selfErr := appAdapter.RecordApproval(context.Background(), contracts.ApprovalRecord{
		ID:          "app-self-" + suffix,
		TenantID:    pinTenant,
		RequesterID: "alice",
		ApproverID:  "alice",
		PlanHash:    planHash,
		TemplateSHA: plan.TemplateSHA,
		PolicySHA:   plan.PolicySHA,
		BudgetUnits: 1,
		ExpiresAt:   time.Now().Add(time.Hour),
	})
	if selfErr == nil {
		t.Fatal("expected self-approval to be rejected")
	}

	if err := appAdapter.RecordApproval(context.Background(), contracts.ApprovalRecord{
		ID:          "app-expired-" + suffix,
		TenantID:    pinTenant,
		RequesterID: "alice",
		ApproverID:  "bob",
		PlanHash:    planHash,
		TemplateSHA: plan.TemplateSHA,
		PolicySHA:   plan.PolicySHA,
		BudgetUnits: 1,
		ExpiresAt:   time.Now().Add(-time.Minute),
	}); err != nil {
		t.Fatalf("unexpected RecordApproval error: %v", err)
	}
	pinCtx := infradb.WithTenantScope(context.Background(), pinTenant)
	if expErr := appAdapter.VerifyAndConsumeApproval(pinCtx, "app-expired-"+suffix, plan, 10); !errors.IsConflictError(expErr) {
		t.Fatalf("expected conflict error for expired approval, got: %v", expErr)
	}

	if err := appAdapter.RecordApproval(pinCtx, contracts.ApprovalRecord{
		ID:          "app-valid-" + suffix,
		TenantID:    pinTenant,
		RequesterID: "alice",
		ApproverID:  "bob",
		PlanHash:    planHash,
		TemplateSHA: plan.TemplateSHA,
		PolicySHA:   plan.PolicySHA,
		BudgetUnits: 2,
		ExpiresAt:   time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("unexpected RecordApproval error: %v", err)
	}

	resCfg := resilience.DefaultResilienceConfig()
	clAdapter := newGKEAdapter(t, resCfg)
	crAdapter := adapters.NewCloudResourceClientAdapter(cloudresource.NewCloudResourceClient(resCfg, fake.NewSimpleClientset()))
	svc := service.NewSelfServiceProvisioningService(clAdapter, crAdapter)
	svc.SetApprovalPort(appAdapter)

	driftedPlan := plan
	driftedPlan.TemplateSHA = "tpl-sha-v2"
	driftedCtx := service.WithApprovalPin(pinCtx, "app-valid-"+suffix, driftedPlan, 5)
	if _, driftErr := svc.ProvisionCluster(driftedCtx, createTestClusterSpec(pinName)); !errors.IsConflictError(driftErr) {
		t.Fatalf("expected conflict error when template SHA drifts mid-saga, got: %v", driftErr)
	}

	overBudgetCtx := service.WithApprovalPin(pinCtx, "app-valid-"+suffix, plan, 1)
	if _, budgetErr := svc.ProvisionCluster(overBudgetCtx, createTestClusterSpec(pinName)); !errors.IsConflictError(budgetErr) {
		t.Fatalf("expected conflict error when aggregate period budget exceeded, got: %v", budgetErr)
	}

	validCtx := service.WithApprovalPin(pinCtx, "app-valid-"+suffix, plan, 5)
	if _, okErr := svc.ProvisionCluster(validCtx, createTestClusterSpec(pinName)); okErr != nil {
		t.Fatalf("expected valid pinned plan to provision, got: %v", okErr)
	}
}

func TestSelfService_GovernanceRules_StateMachine_And_Saga(t *testing.T) {
	if err := rules.ValidateDataSafeCompensation(true, false, false); !errors.IsConflictError(err) {
		t.Fatalf("INV-06: expected conflict when data-bearing resource lacks retention decision, got: %v", err)
	}
	if err := rules.ValidateDataSafeCompensation(true, true, true); !errors.IsConflictError(err) {
		t.Fatalf("EC-14: expected conflict when ephemeral TTL touches data-bearing resource, got: %v", err)
	}
	if err := rules.ValidateDataSafeCompensation(true, true, false); err != nil {
		t.Fatalf("INV-06: expected valid retention decision to pass, got: %v", err)
	}

	dag := rules.BuildTeardownDAGOrder()
	if len(dag) != 3 || dag[0] != "DNS" || dag[2] != "RESOURCE" {
		t.Fatalf("INV-07: unexpected teardown DAG order: %v", dag)
	}

	if err := rules.ValidateSingleMutationPath("orchestrator-sa", false); err == nil {
		t.Fatal("INV-08: expected direct mutation outside owning API to be forbidden")
	}

	retryable, waitSec := rules.ClassifyStepError(429, 45, 1, 5)
	if !retryable || waitSec != 45 {
		t.Fatalf("INV-11/EC-04: expected retryable=true wait=45 on 429, got retryable=%v wait=%d", retryable, waitSec)
	}
	retryableMax, _ := rules.ClassifyStepError(503, 0, 5, 5)
	if retryableMax {
		t.Fatal("INV-11: expected bounded retries to stop at maxAttempts")
	}

	if ready, _ := rules.EvaluateObservedReady("Synced", "Healthy", 0); ready {
		t.Fatal("INV-12: expected READY=false when availableReplicas=0")
	}
	if ready, _ := rules.EvaluateObservedReady("Synced", "Healthy", 2); !ready {
		t.Fatal("INV-12: expected READY=true when Synced, Healthy, and replicas>=1")
	}

	if err := rules.ScanManifestsForSecrets(map[string]string{"deploy.yaml": "token: ghp_secret123"}); err == nil {
		t.Fatal("INV-13: expected secret scan to reject embedded token")
	}
	if err := rules.ValidateTraceabilityLabels("req-1", "team-a", "cc-1", ""); err == nil {
		t.Fatal("INV-14: expected traceability validation to reject empty userId")
	}

	altZone, zoneErr := rules.SelectAlternateZoneOrFamily("us-central1-a", []string{"us-central1-a", "us-central1-b"})
	if zoneErr != nil || altZone != "us-central1-b" {
		t.Fatalf("EC-06: expected fallback zone us-central1-b, got %q (%v)", altZone, zoneErr)
	}

	if err := machines.ValidateTransition(machines.StateCompensating, machines.StateOrphanedDirty); err != nil {
		t.Fatalf("EC-07: expected COMPENSATING -> ORPHANED_DIRTY to be valid, got: %v", err)
	}
	if err := machines.ValidateTransition(machines.StateReady, machines.StatePending); err == nil {
		t.Fatal("expected invalid transition READY -> PENDING to fail")
	}

	steps := workflows.BuildProvisioningSagaSteps()
	if len(steps) != 4 {
		t.Fatalf("expected 4 saga steps, got %d", len(steps))
	}
	if act := workflows.ResolvePointOfNoReturnAction(true, true); act != "FORWARD_COMPLETE" {
		t.Fatalf("EC-08: expected FORWARD_COMPLETE, got %s", act)
	}

	gov := adapters.NewPostgresProvisioningGovernanceAdapter(openDatabase(t))
	suffix := uniqueSuffix()
	govTenant := "tenant-gov-" + suffix
	govCtx := infradb.WithTenantScope(context.Background(), govTenant)
	if err := gov.EnterDNSCooldown(govCtx, govTenant, "Api-"+suffix+".Example.COM", time.Minute); err != nil {
		t.Fatalf("unexpected EnterDNSCooldown error: %v", err)
	}
	inCooldown, _ := gov.IsDNSInCooldown(govCtx, "api-"+suffix+".example.com")
	if !inCooldown {
		t.Fatal("INV-07: expected normalized DNS name to be in cooldown")
	}
	if err := gov.AcquireSagaLock(context.Background(), "svc-"+suffix, govTenant, "PROVISION"); err != nil {
		t.Fatalf("unexpected AcquireSagaLock error: %v", err)
	}
	if err := gov.AcquireSagaLock(context.Background(), "svc-"+suffix, govTenant, "DECOMMISSION"); !errors.IsConflictError(err) {
		t.Fatalf("EC-13: expected conflict when decommission races active provision lock, got: %v", err)
	}
}
