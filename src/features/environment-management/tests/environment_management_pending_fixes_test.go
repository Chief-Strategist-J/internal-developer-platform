package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/shared/constants"
)

type testBillingPort struct {
	acct string
	err  error
}

func (b testBillingPort) ResolveTenantBillingAccount(_ context.Context, _ string) (string, error) {
	return b.acct, b.err
}

type fakeAttestPort struct {
	admitted bool
	reason   string
	err      error
}

func (f fakeAttestPort) VerifyArtifactForPromotion(_ context.Context, _, _, _ string) (bool, string, error) {
	return f.admitted, f.reason, f.err
}

func TestCloudBuildPipeline_PlanGCSAndStepRouting(t *testing.T) {
	ctx := context.Background()
	var capturedBodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		capturedBodies = append(capturedBodies, string(raw))
		if strings.Contains(string(raw), "-out=tfplan.binary") {
			_, _ = w.Write([]byte(`{"id":"b-plan","status":"SUCCESS","planHash":"sha256:real-plan-42"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"b-step","status":"SUCCESS"}`))
	}))
	defer srv.Close()

	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		CIRunnerBaseURL: srv.URL, ResourceManagerBaseURL: srv.URL,
		CloudBuildProjectID: "cb-proj", TFStateBucket: "bucket-cb",
		Endpoints: loadTestExternalEndpoints(t),
	})

	planHash, err := cp.ExecuteTerraformPlanStep(ctx, "env-cb1", "adopt")
	require.NoError(t, err)
	require.Equal(t, "sha256:real-plan-42", planHash)
	require.Contains(t, capturedBodies[0], `"init"`)
	require.Contains(t, capturedBodies[0], `"-out=tfplan.binary"`)
	require.Contains(t, capturedBodies[0], `"show"`)
	require.Contains(t, capturedBodies[0], `gs://bucket-cb/plans/env-cb1/tfplan.binary`)

	require.NoError(t, cp.ExecuteStepWithPlan(ctx, "env-cb1", "terraform_apply", planHash))
	require.Contains(t, capturedBodies[1], `gs://bucket-cb/plans/env-cb1/tfplan.binary`)
	require.Contains(t, capturedBodies[1], `"apply"`)

	require.NoError(t, cp.ExecuteStep(ctx, "env-cb1", "dns"))
	require.NotContains(t, capturedBodies[2], `"args":["dns"`)

	require.NoError(t, cp.RetireEnvironmentResources(ctx, contracts.Environment{
		EnvUID: "env-cb1", Regions: []string{"us-central1"}, ProjectIDs: map[string]string{"us-central1": "proj-del-1"},
	}))
}

func TestCloudBuildPlan_MissingPlanHashOrJSONFailsClosed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"b-empty","status":"SUCCESS"}`))
	}))
	defer srv.Close()
	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		CIRunnerBaseURL: srv.URL, CloudBuildProjectID: "cb-proj", Endpoints: loadTestExternalEndpoints(t),
	})
	_, err := cp.ExecuteTerraformPlanStep(context.Background(), "env-cb2", "create")
	require.Error(t, err)
	require.Contains(t, err.Error(), "plan_hash or plan_json")
}

func TestCreateBilling_MandatoryRetention_AuditExpanded_FreezeAndPAMApproval(t *testing.T) {
	sfx := testSuffix(t)
	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	clk := &stepClock{now: time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)}
	settings := contracts.DefaultRegistrySettings()
	settings.TFStateBucket = "org-locked-bucket"
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, clk, adapters.UUIDGenerator{}, settings)
	svc.SetBillingPort(testBillingPort{acct: "ba-tenant-live"})

	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "prod-strict" + sfx, Name: "prod-strict" + sfx, FolderID: "folders/1", AllowedRegions: []string{"us-central1"},
		PerimeterID: "perim-1", GuardrailBundleVersion: "v1",
		FreezeWindows: []contracts.FreezeWindow{{
			StartAt: clk.Now().Add(-time.Hour), EndAt: clk.Now().Add(time.Hour), Reason: "year-end freeze",
		}},
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-dev-s" + sfx, Name: "dev" + sfx, ClassRef: "prod-strict" + sfx})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID: "typ-prd-s" + sfx, Name: "prod" + sfx, ClassRef: "prod-strict" + sfx, PromotionFrom: []string{"dev" + sfx}, AllowEmergency: true,
	})
	require.NoError(t, err)

	devEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-bill", AppRef: "pay", TypeRef: "typ-dev-s" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	require.Equal(t, "ba-tenant-live", devEnv.BillingAccount)

	tfCfg, err := svc.RenderEnvironmentTerraform(ctx, devEnv.EnvUID)
	require.NoError(t, err)
	require.Equal(t, "ba-tenant-live", tfCfg.Resources.GoogleProject["env_us_central1"].BillingAccount)

	prdEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-bill", AppRef: "pay", TypeRef: "typ-prd-s" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)

	svc.SetBillingPort(testBillingPort{err: errors.New("billing db down")})
	_, err = svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-bill", AppRef: "pay", TypeRef: "typ-dev-s" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.ErrorIs(t, err, rules.ErrBillingAccountRequired)

	_, err = svc.CreatePromotion(ctx, prdEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID, Digest: "sha256:0123456789abcdef", PlanHash: "ph-1", Requester: "dev@ex.com", AttestationValid: true,
	})
	require.ErrorIs(t, err, rules.ErrPromotionFreeze)

	svc.SetAttestationPort(fakeAttestPort{admitted: false, reason: "unsigned image"})
	_, err = svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "prod-strict" + sfx, Name: "prod-strict" + sfx, FolderID: "folders/1", AllowedRegions: []string{"us-central1"},
		PerimeterID: "perim-1", GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.CreatePromotion(ctx, prdEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID, Digest: "sha256:0123456789abcdef", PlanHash: "ph-1", Requester: "dev@ex.com", AttestationValid: true,
	})
	require.ErrorIs(t, err, rules.ErrPromotionAttestFail)

	grant, err := svc.CreateAccessRequest(ctx, prdEnv.EnvUID, contracts.CreateAccessRequest{
		Requester: "alice@ex.com", Role: "roles/viewer", Justification: "INC-77", DurationSeconds: 600, RequiresApproval: true,
	})
	require.NoError(t, err)
	require.Equal(t, contracts.AccessGrantStatePendingApproval, grant.State)

	router := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(svc), nil, middlewaretest.NewIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	selfApp, _ := json.Marshal(contracts.ApproveAccessRequest{Approver: "alice@ex.com"})
	reqSelf := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPrefix+prdEnv.EnvUID+"/access/"+grant.ID+":approve", bytes.NewReader(selfApp))
	reqSelf.Header.Set("Content-Type", "application/json")
	reqSelf.Header.Set("Idempotency-Key", "acc-self-1")
	reqSelf.Header.Set("X-Tenant-Id", prdEnv.TenantRef)
	reqSelf.Header.Set(middlewaretest.HeaderPrincipal, "alice@ex.com")
	reqSelf = reqSelf.WithContext(infradb.WithTenantScope(reqSelf.Context(), prdEnv.TenantRef))
	require.Equal(t, http.StatusUnprocessableEntity, doMuxReq(mux, reqSelf).Code)

	peerApp, _ := json.Marshal(contracts.ApproveAccessRequest{Approver: "sec-lead@ex.com"})
	reqPeer := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPrefix+prdEnv.EnvUID+"/access/"+grant.ID+":approve", bytes.NewReader(peerApp))
	reqPeer.Header.Set("Content-Type", "application/json")
	reqPeer.Header.Set("Idempotency-Key", "acc-peer-1")
	reqPeer.Header.Set("X-Tenant-Id", prdEnv.TenantRef)
	reqPeer.Header.Set(middlewaretest.HeaderPrincipal, "sec-lead@ex.com")
	reqPeer = reqPeer.WithContext(infradb.WithTenantScope(reqPeer.Context(), prdEnv.TenantRef))
	peerRec := doMuxReq(mux, reqPeer)
	require.Equal(t, http.StatusOK, peerRec.Code, peerRec.Body.String())
	require.Equal(t, int64(600), cp.PAMGrants[prdEnv.EnvUID+":alice@ex.com"])

	_, err = svc.RetireEnvironment(ctx, prdEnv.EnvUID)
	require.ErrorIs(t, err, rules.ErrRetentionRequired)
	retired, err := svc.RetireEnvironment(ctx, prdEnv.EnvUID, contracts.RetireEnvironmentRequest{RetentionDecision: "retain_30d"})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateRetired, retired.State)
	require.Contains(t, cp.ExecutedSteps, prdEnv.EnvUID+":gcp_projects_delete")

	auditFindings, err := rules.EvaluateAdoptionAudit(contracts.AdoptionAuditInput{
		ParentFolderID: "folders/1", PublicBuckets: []string{"gs://public-leak-bkt"}, ExistingPerimeter: "accessPolicies/1/servicePerimeters/old",
	}, "folders/1")
	require.NoError(t, err)
	require.Contains(t, auditFindings, "resource:public_bucket:gs://public-leak-bkt")
	require.Contains(t, auditFindings, "network:existing_perimeter_conflict:accessPolicies/1/servicePerimeters/old")
}
