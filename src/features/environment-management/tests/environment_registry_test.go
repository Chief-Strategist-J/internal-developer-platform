/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY TESTS (V.3 role 16)

 1. Role:
    - Verifies EnvironmentClass, EnvironmentType, Environment, EphemeralPreview,
    CrossEnvFlow, Promotion, and AccessRequest lifecycles and invariants EM-01..EM-18.
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	envmgmt "internal-developer-platform/src/features/environment-management"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

func TestEnvironmentRegistryLifecycleAndInvariants(t *testing.T) {
	sfx := testSuffix(t)
	ctx := tenantCtx("tenant-a" + sfx)
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())

	ttlMax := int64(3600)
	nonprodClass, err := regSvc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID:                     "class-nonprod",
		Name:                   "nonprod", // flow rules key on the literal class names, so the names stay unsuffixed
		FolderID:               "folders/111",
		AllowedRegions:         []string{"us-central1", "us-east1"},
		PerimeterID:            "accessPolicies/1/servicePerimeters/nonprod",
		TTLMaxSeconds:          &ttlMax,
		DataPolicy:             "synthetic-only",
		TFStateBucket:          "tfstate-nonprod-test",
		GuardrailBundleVersion: "v1.0.0",
	})
	require.NoError(t, err)

	prodClass, err := regSvc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID:                     "class-prod",
		Name:                   "prod",
		FolderID:               "folders/222",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "accessPolicies/1/servicePerimeters/prod",
		DataPolicy:             "production",
		TFStateBucket:          "tfstate-prod-test",
		GuardrailBundleVersion: "v1.0.0",
	})
	require.NoError(t, err)

	_, err = regSvc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID:       "type-dev" + sfx,
		Name:     "dev" + sfx,
		ClassRef: nonprodClass.ID,
	})
	require.NoError(t, err)

	_, err = regSvc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID:            "type-prod" + sfx,
		Name:          "prod" + sfx,
		ClassRef:      prodClass.ID,
		PromotionFrom: []string{"dev" + sfx},
	})
	require.NoError(t, err)

	_, err = regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx,
		AppRef:    "app-1",
		TypeRef:   "type-dev" + sfx,
		Mode:      contracts.EnvironmentModeCreate,
		Regions:   []string{"eu-west1"},
	})
	require.Error(t, err)

	devEnv, err := regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx,
		AppRef:    "app-1",
		TypeRef:   "type-dev" + sfx,
		Mode:      contracts.EnvironmentModeCreate,
		Regions:   []string{"us-central1"},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateReady, devEnv.State)

	prodEnv, err := regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx,
		AppRef:    "app-1",
		TypeRef:   "type-prod" + sfx,
		Mode:      contracts.EnvironmentModeCreate,
		Regions:   []string{"us-central1"},
	})
	require.NoError(t, err)

	_, err = regSvc.CreateFlow(ctx, contracts.CreateFlowRequest{
		SourceEnv:  devEnv.EnvUID,
		TargetEnv:  prodEnv.EnvUID,
		Kind:       contracts.FlowKindSharedService,
		Services:   []string{"storage.googleapis.com"},
		Methods:    []string{"GetObject"},
		Identities: []string{"sa@proj.iam.gserviceaccount.com"},
		Direction:  "egress",
		TTLSeconds: 600,
	})
	require.Error(t, err)

	promo, err := regSvc.CreatePromotion(ctx, prodEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID,
		Digest:    "sha256:abcdef1234567890",
		PlanHash:  "plan-hash-1",
		Requester: "alice@example.com",
	})
	require.NoError(t, err)

	_, err = regSvc.ApprovePromotion(ctx, promo.ID, contracts.ApprovePromotionRequest{
		Approver: "alice@example.com",
		PlanHash: "plan-hash-1",
	})
	require.Error(t, err)

	approvedPromo, err := regSvc.ApprovePromotion(ctx, promo.ID, contracts.ApprovePromotionRequest{
		Approver: "bob@example.com",
		PlanHash: "plan-hash-1",
	})
	require.NoError(t, err)
	require.Equal(t, contracts.PromotionStateApproved, approvedPromo.State)

	preview, err := regSvc.CreatePreview(ctx, contracts.CreatePreviewRequest{
		TenantRef:  "tenant-a" + sfx,
		AppRef:     "app-1",
		PRRef:      "pr-42",
		TypeRef:    "type-dev" + sfx,
		TTLSeconds: 7200,
	})
	require.NoError(t, err)
	require.Equal(t, int64(3600), preview.TTLSeconds)

	reaped, err := regSvc.ReapExpiredPreviews(ctx, time.Now().UTC().Add(2*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 1, reaped)

	grant, err := regSvc.CreateAccessRequest(ctx, prodEnv.EnvUID, contracts.CreateAccessRequest{
		Requester:       "oncall@example.com",
		Role:            "roles/viewer",
		Justification:   "INC-123",
		DurationSeconds: 1800,
	})
	require.NoError(t, err)
	require.Equal(t, contracts.AccessGrantStateActive, grant.State)
}

func TestEnvironmentRegistryHTTPRoutes(t *testing.T) {
	sfx := testSuffix(t)
	_, bootErr := envmgmt.BuildModuleWithError(envmgmt.ModuleDeps{})
	require.Error(t, bootErr)

	mod := envmgmt.BuildModule(envmgmt.ModuleDeps{
		DB:           openRequiredTestDB(t),
		Provisioner:  newProjectProvisionerDouble(),
		ControlPlane: newControlPlaneDouble(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	body, _ := json.Marshal(contracts.EnvironmentClass{
		ID:                     "class-nonprod" + sfx,
		Name:                   "nonprod" + sfx,
		FolderID:               "folders/111",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "p-1",
		GuardrailBundleVersion: "v1",
	})
	req := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	getReq := httptest.NewRequest(http.MethodGet, constants.EndpointEnvClasses, nil)
	getRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)

	typeBody, _ := json.Marshal(contracts.EnvironmentType{
		ID:            "type-dev" + sfx,
		Name:          "dev" + sfx,
		ClassRef:      "class-nonprod" + sfx,
		PromotionFrom: []string{},
	})
	typeReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvTypes, bytes.NewReader(typeBody))
	typeReq.Header.Set("Content-Type", "application/json")
	typeRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(typeRec, typeReq)
	require.Equal(t, http.StatusOK, typeRec.Code)

	planBody, _ := json.Marshal(contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx,
		AppRef:    "app-1",
		TypeRef:   "type-dev" + sfx,
		Mode:      contracts.EnvironmentModeCreate,
		Regions:   []string{"us-central1"},
	})
	planReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPlan, bytes.NewReader(planBody))
	planReq.Header.Set("Content-Type", "application/json")
	planRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(planRec, planReq)
	require.Equal(t, http.StatusOK, planRec.Code)

	envReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironments, bytes.NewReader(planBody))
	envReq.Header.Set("Content-Type", "application/json")
	envRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(envRec, envReq)
	require.Equal(t, http.StatusAccepted, envRec.Code, envRec.Body.String())

	var envWrap struct {
		Success bool                  `json:"success"`
		Data    contracts.Environment `json:"data"`
	}
	require.NoError(t, json.Unmarshal(envRec.Body.Bytes(), &envWrap))
	require.True(t, envWrap.Success)
	createdEnv := envWrap.Data
	require.NotEmpty(t, createdEnv.EnvUID)

	auditReq := httptest.NewRequest(http.MethodGet, constants.EndpointEnvironmentsPrefix+createdEnv.EnvUID+"/audit", nil)
	auditRec := httptest.NewRecorder()
	middlewaretest.As(mux, createdEnv.TenantRef).ServeHTTP(auditRec, auditReq)
	require.Equal(t, http.StatusOK, auditRec.Code)

	accessBody, _ := json.Marshal(contracts.CreateAccessRequest{
		Requester:       "dev@example.com",
		Role:            "roles/viewer",
		Justification:   "INC-456",
		DurationSeconds: 600,
	})
	accReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPrefix+createdEnv.EnvUID+"/access-requests", bytes.NewReader(accessBody))
	accReq.Header.Set("Content-Type", "application/json")
	accRec := httptest.NewRecorder()
	accReq.Header.Set(middlewaretest.HeaderPrincipal, "dev@example.com")
	middlewaretest.As(mux, createdEnv.TenantRef).ServeHTTP(accRec, accReq)
	require.Equal(t, http.StatusCreated, accRec.Code)

	retireBody, _ := json.Marshal(contracts.RetireEnvironmentRequest{RetentionDecision: "retain_30d"})
	retireReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPrefix+createdEnv.EnvUID+":retire", bytes.NewReader(retireBody))
	retireReq.Header.Set("Content-Type", "application/json")
	retireReq.Header.Set("Content-Type", "application/json")
	retireRec := httptest.NewRecorder()
	middlewaretest.As(mux, createdEnv.TenantRef).ServeHTTP(retireRec, retireReq)
	require.Equal(t, http.StatusAccepted, retireRec.Code)

	tfCfg, err := rules.RenderTerraformConfig(createdEnv, contracts.EnvironmentClass{
		ID:            "class-nonprod" + sfx,
		FolderID:      "folders/111",
		PerimeterID:   "p-1",
		TFStateBucket: "tfstate-test-bucket",
	}, nil)
	require.NoError(t, err)
	require.True(t, tfCfg.AdditiveIAMOnly)
	require.True(t, tfCfg.StateLocked)
	require.NotEmpty(t, tfCfg.ConfigDigestHash)
}

func TestEnvironmentRegistryTracing_EmitsSpans(t *testing.T) {
	sfx := testSuffix(t)
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(prev)

	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())

	_, err := regSvc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID:                     "class-nonprod" + sfx,
		Name:                   "nonprod" + sfx,
		FolderID:               "folders/111",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "p-1",
		TFStateBucket:          "tfstate-trace-test",
		GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = regSvc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID:       "type-dev" + sfx,
		Name:     "dev" + sfx,
		ClassRef: "class-nonprod" + sfx,
	})
	require.NoError(t, err)

	_, err = regSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx,
		AppRef:    "app-1",
		TypeRef:   "type-dev" + sfx,
		Mode:      contracts.EnvironmentModeCreate,
		Regions:   []string{"us-central1"},
	})
	require.NoError(t, err)

	spans := sr.Ended()
	require.GreaterOrEqual(t, len(spans), 2)
	var foundCreate, foundPlan bool
	for _, sp := range spans {
		if sp.Name() == "environment-management.service.create_or_adopt" {
			foundCreate = true
		}
		if sp.Name() == "environment-management.service.plan" {
			foundPlan = true
		}
		var hasCodeFunc, hasCodeFile, hasCodeLine bool
		for _, attr := range sp.Attributes() {
			switch attr.Key {
			case "code.function.name":
				hasCodeFunc = attr.Value.AsString() != ""
			case "code.file.path":
				hasCodeFile = attr.Value.AsString() != ""
			case "code.line.number":
				hasCodeLine = attr.Value.AsInt64() > 0
			}
		}
		require.True(t, hasCodeFunc)
		require.True(t, hasCodeFile)
		require.True(t, hasCodeLine)
	}
	require.True(t, foundCreate)
	require.True(t, foundPlan)
}

type stubAuthorizer struct {
	actions []authz.Action
}

func (s *stubAuthorizer) Check(_ context.Context, _ authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (s *stubAuthorizer) AuthenticateAndAuthorizeHTTP(_ context.Context, _ string, req authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	s.actions = append(s.actions, req.Action)
	return &authz.SubjectContext{ID: "u-1", TenantID: "tenant-a", Roles: []string{"PlatformAdmin"}}, nil
}

func (s *stubAuthorizer) VerifyImpersonation(_ context.Context, _ bool, _ bool, _ bool) error {
	return nil
}

func (s *stubAuthorizer) VerifyDelegationScope(_ context.Context, _ bool, _ string, _ string) error {
	return nil
}

func setupSeededRegistry(t *testing.T, ctx context.Context) (*service.EnvironmentRegistryService, *adapters.PostgresRegistryAdapter) {
	sfx := testSuffix(t)
	t.Helper()
	repo := newPostgresRegistry(t)
	svc := service.NewEnvironmentRegistryServiceWithDeps(repo, newControlPlaneDouble(), adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "class-nonprod" + sfx, Name: "nonprod" + sfx, FolderID: "folders/111",
		AllowedRegions: []string{"us-central1", "us-east1"}, PerimeterID: "p-1", TFStateBucket: "tfstate-update-test", GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "type-dev" + sfx, Name: "dev" + sfx, ClassRef: "class-nonprod" + sfx})
	require.NoError(t, err)
	return svc, repo
}

func TestUpdateEnvironment_AndRetireProjectIDNonReuse(t *testing.T) {
	sfx := testSuffix(t)
	ctx := platformCtx()
	svc, repo := setupSeededRegistry(t, ctx)
	env, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx, AppRef: "app-1", TypeRef: "type-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	_, err = svc.UpdateEnvironment(ctx, env.EnvUID, contracts.UpdateEnvironmentRequest{AddRegions: []string{"eu-west1"}})
	require.Error(t, err)
	updated, err := svc.UpdateEnvironment(ctx, env.EnvUID, contracts.UpdateEnvironmentRequest{AddRegions: []string{"us-east1"}})
	require.NoError(t, err)
	require.Len(t, updated.ProjectIDs, 2)
	retired, err := svc.RetireEnvironment(ctx, env.EnvUID, contracts.RetireEnvironmentRequest{RetentionDecision: "destroy"})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateRetired, retired.State)
	isRetired, err := repo.IsProjectIDRetired(ctx, updated.ProjectIDs["us-central1"])
	require.NoError(t, err)
	require.True(t, isRetired)
	_, err = svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-a" + sfx, AppRef: "app-2", TypeRef: "type-dev" + sfx, Mode: contracts.EnvironmentModeAdopt,
		ExistingProjectIDs: map[string]string{"us-central1": updated.ProjectIDs["us-central1"]},
	})
	require.Error(t, err)
}

func TestEnvironmentManagementRouter_RBACAndIdempotency(t *testing.T) {
	stub := &stubAuthorizer{}
	mod := envmgmt.BuildModule(envmgmt.ModuleDeps{
		DB:                    openRequiredTestDB(t),
		Provisioner:           newProjectProvisionerDouble(),
		ControlPlane:          newControlPlaneDouble(),
		RBACMiddleware:        middleware.NewRBACMiddleware(stub),
		IdempotencyMiddleware: middlewaretest.NewMemoryIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	getReq := httptest.NewRequest(http.MethodGet, constants.EndpointEnvironments+"?tenantRef=tenant-a", nil)
	getReq.Header.Set("Authorization", "Bearer tok")
	getRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(getRec, getReq)
	require.Equal(t, http.StatusOK, getRec.Code)
	require.Equal(t, []authz.Action{authz.ActionRead}, stub.actions)
	postReq1 := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewBufferString(`{"id":"c1","name":"n","folder_id":"folders/1","allowed_regions":["us-central1"],"perimeter_id":"p","guardrail_bundle_version":"v1"}`))
	postReq1.Header.Set("Content-Type", "application/json")
	postReq1.Header.Set("Authorization", "Bearer tok")
	postReq1.Header.Set("Idempotency-Key", "k-env-1")
	postRec1 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(postRec1, postReq1)
	require.Equal(t, http.StatusOK, postRec1.Code)
	require.Equal(t, authz.ActionWrite, stub.actions[1])
	postReq2 := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewBufferString(`{"id":"c2","name":"n","folder_id":"folders/1","allowed_regions":["us-central1"],"perimeter_id":"p","guardrail_bundle_version":"v1"}`))
	postReq2.Header.Set("Content-Type", "application/json")
	postReq2.Header.Set("Authorization", "Bearer tok")
	postReq2.Header.Set("Idempotency-Key", "k-env-1")
	postRec2 := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(postRec2, postReq2)
	require.Equal(t, http.StatusUnprocessableEntity, postRec2.Code)
}

func TestServiceOrchestration_PR_Drift_FlowExpiry_Outbox_And_Rollout(t *testing.T) {
	sfx := testSuffix(t)
	ctx := tenantCtx("t-orch" + sfx)
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "cls-prod" + sfx, Name: "prod" + sfx, FolderID: "folders/p", AllowedRegions: []string{"us-central1"},
		PerimeterID: "perm-prod", TFStateBucket: "tfstate-orch-test", GuardrailBundleVersion: "v1", ApproverRoles: []string{"sec-lead"},
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-dev" + sfx, Name: "dev" + sfx, ClassRef: "cls-prod" + sfx})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-prd" + sfx, Name: "prod" + sfx, ClassRef: "cls-prod" + sfx, PromotionFrom: []string{"dev" + sfx}})
	require.NoError(t, err)
	devEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-orch" + sfx, AppRef: "app-1", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, cp.CommittedPRs[devEnv.TerraformStack])
	verifyOrchestratedPromotionAndDrift(t, ctx, svc, cp, regRepo, devEnv)
}

func verifyOrchestratedPromotionAndDrift(t *testing.T, ctx context.Context, svc *service.EnvironmentRegistryService, cp *controlPlaneDouble, repo *adapters.PostgresRegistryAdapter, devEnv contracts.Environment) {
	sfx := testSuffix(t)
	t.Helper()
	prdEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-orch" + sfx, AppRef: "app-1", TypeRef: "typ-prd" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	promo, err := svc.CreatePromotion(ctx, prdEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID, Digest: "sha256:abcdef1234", PlanHash: "ph-o1", Requester: "dev@ex.com",
	})
	require.NoError(t, err)
	approved, err := svc.ApprovePromotion(ctx, promo.ID, contracts.ApprovePromotionRequest{Approver: "sec@ex.com", ApproverRole: "sec-lead", PlanHash: "ph-o1"})
	require.NoError(t, err)
	require.NotEmpty(t, approved.PRURL)
	rolled, err := svc.ExecutePromotionRollout(ctx, promo.ID, false)
	require.NoError(t, err)
	require.Equal(t, contracts.PromotionStateCompleted, rolled.State)
	cp.DriftResults[prdEnv.TerraformStack] = contracts.TerraformDriftResult{Stack: prdEnv.TerraformStack, ExitCode: 2, Findings: []string{"iam manual bind"}}
	drift, err := svc.ScanEnvironmentDrift(ctx, prdEnv.EnvUID)
	require.NoError(t, err)
	require.True(t, drift.DriftDetected)
	require.Equal(t, "PAGE_SECURITY_REVERT", drift.ActionRequired)
	relayed, err := svc.RelayOutboxEvents(ctx, 50)
	require.NoError(t, err)
	require.GreaterOrEqual(t, relayed, 2)
	require.NotEmpty(t, cp.PublishedEvents)
	expiredFlow := contracts.CrossEnvFlow{ID: "fl-exp" + sfx, TenantRef: "t-orch" + sfx, Kind: contracts.FlowKindSharedService, SourceEnv: devEnv.EnvUID, TargetEnv: prdEnv.EnvUID, State: contracts.FlowStateActive, ExpiresAt: time.Now().UTC().Add(-time.Minute)}
	require.NoError(t, repo.SaveFlow(ctx, expiredFlow))
	expCnt, err := svc.ExpireElapsedFlows(ctx, time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, 1, expCnt)
	require.True(t, cp.RevokedFlows["fl-exp"+sfx])
}

func TestAPIContractV2_Envelope_ProblemDetails_StrictJSON_IfMatch_Idempotency(t *testing.T) {
	stub := &stubAuthorizer{}
	mod := envmgmt.BuildModule(envmgmt.ModuleDeps{
		DB:                    openRequiredTestDB(t),
		Provisioner:           newProjectProvisionerDouble(),
		ControlPlane:          newControlPlaneDouble(),
		RBACMiddleware:        middleware.NewRBACMiddleware(stub),
		IdempotencyMiddleware: middlewaretest.NewMemoryIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	missingKeyReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewBufferString(`{}`))
	missingKeyReq.Header.Set("Content-Type", "application/json")
	missingKeyReq.Header.Set("Authorization", "Bearer tok")
	missingKeyRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(missingKeyRec, missingKeyReq)
	require.Equal(t, http.StatusBadRequest, missingKeyRec.Code)
	require.Contains(t, missingKeyRec.Header().Get("Content-Type"), "application/problem+json")
	require.Contains(t, missingKeyRec.Body.String(), `"IDEMPOTENCY_KEY_MISSING"`)

	unkReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewBufferString(`{"id":"c1","name":"n","folder_id":"f/1","allowed_regions":["us-central1"],"perimeter_id":"p","unknown_field":1}`))
	unkReq.Header.Set("Content-Type", "application/json")
	unkReq.Header.Set("Authorization", "Bearer tok")
	unkReq.Header.Set("Idempotency-Key", "k-unk-1")
	unkRec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(unkRec, unkReq)
	require.Equal(t, http.StatusBadRequest, unkRec.Code)
	require.Contains(t, unkRec.Body.String(), `"VALIDATION_FAILED"`)
	verifyTenantMismatchAndIfMatch(t, mux)
}

func verifyTenantMismatchAndIfMatch(t *testing.T, mux *http.ServeMux) {
	t.Helper()
	sfx := testSuffix(t)
	clsReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewBufferString(`{"id":"c-v2`+sfx+`","name":"nonprod`+sfx+`","folder_id":"f/1","allowed_regions":["us-central1","us-east1"],"perimeter_id":"p","guardrail_bundle_version":"v1"}`))
	clsReq.Header.Set("Content-Type", "application/json")
	clsReq.Header.Set("Authorization", "Bearer tok")
	clsReq.Header.Set("Idempotency-Key", "k-v2-cls")
	require.Equal(t, http.StatusOK, doMuxReq(mux, clsReq).Code)
	typReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvTypes, bytes.NewBufferString(`{"id":"t-v2`+sfx+`","name":"dev`+sfx+`","class_ref":"c-v2`+sfx+`"}`))
	typReq.Header.Set("Content-Type", "application/json")
	typReq.Header.Set("Authorization", "Bearer tok")
	typReq.Header.Set("Idempotency-Key", "k-v2-typ")
	require.Equal(t, http.StatusOK, doMuxReq(mux, typReq).Code)
	badTenantReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironments, bytes.NewBufferString(`{"tenant_ref":"tenant-evil","app_ref":"app","type_ref":"t-v2`+sfx+`","mode":"create","regions":["us-central1"]}`))
	badTenantReq.Header.Set("Content-Type", "application/json")
	badTenantReq.Header.Set("Authorization", "Bearer tok")
	badTenantReq.Header.Set("Idempotency-Key", "k-v2-badt")
	badTenantRec := doMuxReq(mux, badTenantReq)
	require.Equal(t, http.StatusForbidden, badTenantRec.Code)
	require.Contains(t, badTenantRec.Body.String(), `"TENANT_MISMATCH"`)
	envReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironments, bytes.NewBufferString(`{"tenant_ref":"tenant-a","app_ref":"app","type_ref":"t-v2`+sfx+`","mode":"create","regions":["us-central1"]}`))
	envReq.Header.Set("Content-Type", "application/json")
	envReq.Header.Set("Authorization", "Bearer tok")
	envReq.Header.Set("Idempotency-Key", "k-v2-env")
	envRec := doMuxReq(mux, envReq)
	require.Equal(t, http.StatusAccepted, envRec.Code, envRec.Body.String())
	require.Equal(t, `"1"`, envRec.Header().Get("ETag"))
	var wrap struct {
		Success bool                  `json:"success"`
		Data    contracts.Environment `json:"data"`
	}
	require.NoError(t, json.Unmarshal(envRec.Body.Bytes(), &wrap))
	patchNoMatch := httptest.NewRequest(http.MethodPatch, constants.EndpointEnvironmentsPrefix+wrap.Data.EnvUID, bytes.NewBufferString(`{"add_regions":["us-east1"]}`))
	patchNoMatch.Header.Set("Content-Type", "application/json")
	patchNoMatch.Header.Set("Authorization", "Bearer tok")
	patchNoMatch.Header.Set("Idempotency-Key", "k-v2-p1")
	require.Equal(t, http.StatusPreconditionRequired, doMuxReq(mux, patchNoMatch).Code)
	patchStale := httptest.NewRequest(http.MethodPatch, constants.EndpointEnvironmentsPrefix+wrap.Data.EnvUID, bytes.NewBufferString(`{"add_regions":["us-east1"]}`))
	patchStale.Header.Set("Content-Type", "application/json")
	patchStale.Header.Set("Authorization", "Bearer tok")
	patchStale.Header.Set("Idempotency-Key", "k-v2-p2")
	patchStale.Header.Set("If-Match", `"99"`)
	require.Equal(t, http.StatusPreconditionFailed, doMuxReq(mux, patchStale).Code)
	patchOK := httptest.NewRequest(http.MethodPatch, constants.EndpointEnvironmentsPrefix+wrap.Data.EnvUID, bytes.NewBufferString(`{"add_regions":["us-east1"]}`))
	patchOK.Header.Set("Content-Type", "application/json")
	patchOK.Header.Set("Authorization", "Bearer tok")
	patchOK.Header.Set("Idempotency-Key", "k-v2-p3")
	patchOK.Header.Set("If-Match", `"1"`)
	okRec := doMuxReq(mux, patchOK)
	require.Equal(t, http.StatusOK, okRec.Code)
	require.Equal(t, `"2"`, okRec.Header().Get("ETag"))
}

func doMuxReq(mux *http.ServeMux, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

func TestCreateEnvironment_AsyncProvisioningAndPostureGates(t *testing.T) {
	sfx := testSuffix(t)
	ctx := platformCtx()
	repo := newPostgresRegistry(t)
	noCPSvc := service.NewEnvironmentRegistryService(repo)
	_, err := noCPSvc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "cls-gate" + sfx, Name: "nonprod" + sfx, FolderID: "folders/1", AllowedRegions: []string{"us-central1"},
		PerimeterID: "p-1", TFStateBucket: "tfstate-gate-test", GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = noCPSvc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-gate" + sfx, Name: "dev" + sfx, ClassRef: "cls-gate" + sfx})
	require.NoError(t, err)
	envNoCP, err := noCPSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-g" + sfx, AppRef: "app-g", TypeRef: "typ-gate" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateProvisioning, envNoCP.State)
	opNoCP, err := repo.GetOperationByKey(ctx, "env-create:"+envNoCP.EnvUID)
	require.NoError(t, err)
	require.Equal(t, string(contracts.EnvironmentStateProvisioning), opNoCP.Status)

	failCP := newControlPlaneDouble()
	failCP.PostureOverride = &contracts.PostureCheckInput{ProjectExists: true, BillingLinked: true, SharedVPCAttached: false}
	failSvc := service.NewEnvironmentRegistryServiceWithDeps(repo, failCP, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	failedEnv, err := failSvc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "tenant-g" + sfx, AppRef: "app-g2", TypeRef: "typ-gate" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateFailedNeedsHuman, failedEnv.State)
	opFail, err := repo.GetOperationByKey(ctx, "env-create:"+failedEnv.EnvUID)
	require.NoError(t, err)
	failEnv := contracts.EnvironmentStateFailedNeedsHuman
	require.Equal(t, string(failEnv), opFail.Status)
}

func TestDownloadConfigBundle_JSONAndZip_ReadAuthz_AndOrphanReaper(t *testing.T) {
	sfx := testSuffix(t)
	cfg, cfgErr := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, cfgErr)
	stub := &stubAuthorizer{}
	regRepo := newPostgresRegistry(t)
	mod := envmgmt.BuildModule(envmgmt.ModuleDeps{
		Config: cfg, ProjectRepo: newPostgresProjectRepo(t), RegistryRepo: regRepo,
		Provisioner: newProjectProvisionerDouble(), ControlPlane: newControlPlaneDouble(),
		RBACMiddleware: middleware.NewRBACMiddleware(stub), IdempotencyMiddleware: middlewaretest.NewMemoryIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)

	clsReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvClasses, bytes.NewBufferString(`{"id":"c-dl`+sfx+`","name":"nonprod`+sfx+`","folder_id":"folders/dl","allowed_regions":["us-central1"],"perimeter_id":"ap-dl","guardrail_bundle_version":"v1"}`))
	clsReq.Header.Set("Content-Type", "application/json")
	clsReq.Header.Set("Authorization", "Bearer tok")
	clsReq.Header.Set("Idempotency-Key", "k-dl-cls")
	require.Equal(t, http.StatusOK, doMuxReq(mux, clsReq).Code)
	typReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvTypes, bytes.NewBufferString(`{"id":"t-dl`+sfx+`","name":"dev`+sfx+`","class_ref":"c-dl`+sfx+`"}`))
	typReq.Header.Set("Content-Type", "application/json")
	typReq.Header.Set("Authorization", "Bearer tok")
	typReq.Header.Set("Idempotency-Key", "k-dl-typ")
	require.Equal(t, http.StatusOK, doMuxReq(mux, typReq).Code)

	envReq := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironments, bytes.NewBufferString(`{"tenant_ref":"tenant-a","app_ref":"orders","type_ref":"t-dl`+sfx+`","mode":"create","regions":["us-central1"]}`))
	envReq.Header.Set("Content-Type", "application/json")
	envReq.Header.Set("Authorization", "Bearer tok")
	envReq.Header.Set("Idempotency-Key", "k-dl-env")
	envRec := doMuxReq(mux, envReq)
	require.Equal(t, http.StatusAccepted, envRec.Code)
	var envWrap struct {
		Data contracts.Environment `json:"data"`
	}
	require.NoError(t, json.Unmarshal(envRec.Body.Bytes(), &envWrap))
	envUID := envWrap.Data.EnvUID

	dlJSONReq := httptest.NewRequest(http.MethodGet, constants.EndpointEnvironmentsPrefix+envUID+constants.EndpointConfigDownloadSuffix, nil)
	dlJSONReq.Header.Set("Authorization", "Bearer tok")
	dlJSONRec := doMuxReq(mux, dlJSONReq)
	require.Equal(t, http.StatusOK, dlJSONRec.Code)
	require.NotEmpty(t, dlJSONRec.Header().Get("X-Config-Digest-SHA256"))
	require.Contains(t, dlJSONRec.Header().Get("Content-Disposition"), ".json")
	require.Contains(t, dlJSONRec.Body.String(), "main.tf.json")
	require.Contains(t, dlJSONRec.Body.String(), "terraform.auto.tfvars.json")
	require.Contains(t, dlJSONRec.Body.String(), "k8s-namespace.yaml")

	dlZipReq := httptest.NewRequest(http.MethodGet, constants.EndpointEnvironmentsPrefix+envUID+constants.EndpointConfigDownloadSuffix+"?format=zip", nil)
	dlZipReq.Header.Set("Authorization", "Bearer tok")
	dlZipRec := doMuxReq(mux, dlZipReq)
	require.Equal(t, http.StatusOK, dlZipRec.Code)
	require.Equal(t, "application/zip", dlZipRec.Header().Get("Content-Type"))
	zr, zErr := zip.NewReader(bytes.NewReader(dlZipRec.Body.Bytes()), int64(dlZipRec.Body.Len()))
	require.NoError(t, zErr)
	require.GreaterOrEqual(t, len(zr.File), 3)

	getPreviewReq := httptest.NewRequest(http.MethodGet, constants.EndpointPreviewsPrefix+"missing-preview", nil)
	getPreviewReq.Header.Set("Authorization", "Bearer tok")
	require.Equal(t, http.StatusNotFound, doMuxReq(mux, getPreviewReq).Code)
	getFlowReq := httptest.NewRequest(http.MethodGet, constants.EndpointFlowsPrefix+"missing-flow", nil)
	getFlowReq.Header.Set("Authorization", "Bearer tok")
	require.Equal(t, http.StatusNotFound, doMuxReq(mux, getFlowReq).Code)
	require.Equal(t, authz.ActionRead, stub.actions[len(stub.actions)-1])
	require.Equal(t, authz.ActionRead, stub.actions[len(stub.actions)-2])

	fakeCS := k8sfake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: "preview-orphan-99", Labels: map[string]string{"managed-by": "idp-preview", "preview-id": "does-not-exist"}},
	})
	svc := service.NewEnvironmentRegistryService(regRepo)
	reaper := lifecycle.NewPreviewReaperLifecycle(svc, time.Minute)
	reaper.SetInfraClients(kubernetes.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig()), nil)
	reaper.RunOnce(platformCtx())
	_, nsErr := fakeCS.CoreV1().Namespaces().Get(platformCtx(), "preview-orphan-99", metav1.GetOptions{})
	require.Error(t, nsErr)
}
