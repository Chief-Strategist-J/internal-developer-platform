/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PART B INTEGRATION & PRODUCTION BEHAVIOR TESTS

 1. Purpose:
    - Verifies WIF/STS -> per-function SA impersonation & split Git token, DRY_RUN_SOAK workflow,
      full HCL-JSON backend "gcs" + google_* resources, Cloud Build plan_hash enforcement,
      atomic IPAM CIDR allocation + DataClasses residency + regional KMS/GKE provisioning,
      GCS state detection + POST :re-audit quarantine resume, and DNS -> IAP preview teardown order.
 2. Invariants:
    - Zero inline comments below this header; real httptest.Server wires for every HTTP path.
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

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/domain/rules"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
)

type stepClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *stepClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func seedClassAndTypes(t *testing.T, svc *service.EnvironmentRegistryService, classID string, regions []string) {
	t.Helper()
	ctx := context.Background()
	ttl := int64(3600)
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: classID, Name: classID, FolderID: "folders/1", AllowedRegions: regions,
		PerimeterID: "perim-1", SharedVPCHostByRegion: map[string]string{regions[0]: "host-net-proj"},
		TTLMaxSeconds: &ttl, GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-dev", Name: "dev", ClassRef: classID})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-prod", Name: "prod", ClassRef: classID, PromotionFrom: []string{"dev"}})
	require.NoError(t, err)
}

func TestPartB_DynamicWIF_STSTokenChain_And_SplitGitToken(t *testing.T) {
	var seenImpRoles, seenProjAuth, seenGitAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/identity"):
			_, _ = w.Write([]byte(`{"access_token":"oidc-jwt-1"}`))
		case r.URL.Path == "/v1/token":
			_, _ = w.Write([]byte(`{"access_token":"sts-tok-1"}`))
		case strings.Contains(r.URL.Path, ":generateAccessToken"):
			require.Equal(t, "Bearer sts-tok-1", r.Header.Get("Authorization"))
			seenImpRoles = append(seenImpRoles, r.URL.Path)
			_, _ = w.Write([]byte(`{"accessToken":"imp-tok-` + strings.Split(strings.Split(r.URL.Path, "serviceAccounts/")[1], "@")[0] + `"}`))
		case r.URL.Path == "/v3/projects":
			seenProjAuth = append(seenProjAuth, r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"name":"operations/cp-1","done":true}`))
		case strings.Contains(r.URL.Path, "/pulls"):
			seenGitAuth = append(seenGitAuth, r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"html_url":"https://github.com/org/repo/pull/7"}`))
		case strings.Contains(r.URL.Path, "/git/ref/") || strings.Contains(r.URL.Path, "/git/refs"):
			seenGitAuth = append(seenGitAuth, r.Header.Get("Authorization"))
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(`{"object":{"sha":"deadbeef"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"ref":"refs/heads/feat/x"}`))
		case strings.Contains(r.URL.Path, "/contents/"):
			seenGitAuth = append(seenGitAuth, r.Header.Get("Authorization"))
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write([]byte(`{"commit":{"sha":"c1"}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		MetadataServerBaseURL: srv.URL, STSBaseURL: srv.URL, IAMCredentialsURL: srv.URL,
		GitHostBaseURL: srv.URL, GitProvider: "github", GitHubOwner: "org", GitHubRepo: "repo",
		GitHubBaseBranch: "main", WIFAudience: "//iam.googleapis.com/p/1", GitHostToken: "ghp-secret-git-only",
		BearerToken: "fallback-static", TokenLifetimeSeconds: 900, Endpoints: loadTestExternalEndpoints(t),
		ServiceAccounts: map[string]string{
			constants.RoleSAProjectFactory: "sa-project-factory@p.iam.gserviceaccount.com",
			constants.RoleSAVerifier:       "sa-verifier@p.iam.gserviceaccount.com",
		},
	})
	gcp := adapters.NewGCPHTTPProvisionerAdapter(srv.URL, srv.URL, srv.URL, "static-fallback", 2*time.Second)
	gcp.SetEndpoints(loadTestExternalEndpoints(t))
	gcp.SetTokenProvider(cp.TokenForSARole)

	require.NoError(t, gcp.CreateProject(context.Background(), "proj-wif-1", "folders/1"))
	require.Equal(t, []string{"Bearer imp-tok-sa-project-factory"}, seenProjAuth)

	prURL, err := cp.CommitTerraformAndOpenPR(context.Background(), "env-1", "feat/wif", `{"ok":true}`)
	require.NoError(t, err)
	require.Contains(t, prURL, "/pull/7")
	require.NotEmpty(t, seenGitAuth)
	for _, h := range seenGitAuth {
		require.Equal(t, "Bearer ghp-secret-git-only", h)
	}
	require.NotEmpty(t, seenImpRoles)
}

func TestPartB_PerimeterDryRunSoak_PromoteCleanAndRevokeOnViolation(t *testing.T) {
	ctx := context.Background()
	clk := &stepClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	regRepo := newMemoryRegistryAdapter()
	cp := newMemoryControlPlaneAdapter()
	settings := contracts.DefaultRegistrySettings()
	settings.PerimeterSoakSeconds = 300
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, clk, adapters.UUIDGenerator{}, settings)
	seedClassAndTypes(t, svc, "nonprod", []string{"us-central1"})

	devEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "app-1", TypeRef: "typ-dev", Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	prodEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "app-1", TypeRef: "typ-prod", Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)

	cleanFlow, err := svc.CreateFlow(ctx, contracts.CreateFlowRequest{
		SourceEnv: devEnv.EnvUID, TargetEnv: prodEnv.EnvUID, Kind: contracts.FlowKindPromotion,
		Services: []string{"storage.googleapis.com"}, Methods: []string{"Get"}, Identities: []string{"sa@proj"},
		Direction: "egress", TTLSeconds: 3600,
	})
	require.NoError(t, err)

	staged, err := svc.ApproveFlow(ctx, cleanFlow.ID, contracts.ApproveFlowRequest{Approver: "sec@ex.com"})
	require.NoError(t, err)
	require.Equal(t, contracts.FlowStateDryRunSoak, staged.State)
	require.NotNil(t, staged.DryRunStartedAt)
	require.NotNil(t, staged.SoakUntil)
	require.True(t, cp.DryRunStagedFlows[cleanFlow.ID+":perim-1"])
	require.Empty(t, cp.AppliedFlows[cleanFlow.ID])

	_, err = svc.RenderEnvironmentConfig(ctx, devEnv.EnvUID, contracts.ConfigRenderRequest{
		AppRef: "app-1", Digest: "sha256:0123", EnvValues: map[string]string{"TARGET": prodEnv.ProjectIDs["us-central1"]},
	})
	require.ErrorIs(t, err, rules.ErrCrossEnvHardcoding)

	promoted, err := svc.PromoteSoakedFlows(ctx, clk.Now())
	require.NoError(t, err)
	require.Equal(t, 0, promoted)

	clk.Advance(301 * time.Second)
	promoted, err = svc.PromoteSoakedFlows(ctx, clk.Now())
	require.NoError(t, err)
	require.Equal(t, 1, promoted)

	activeFlow, err := svc.GetFlow(ctx, cleanFlow.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.FlowStateActive, activeFlow.State)
	require.NotEmpty(t, cp.AppliedFlows[cleanFlow.ID])

	badFlow, err := svc.CreateFlow(ctx, contracts.CreateFlowRequest{
		SourceEnv: devEnv.EnvUID, TargetEnv: prodEnv.EnvUID, Kind: contracts.FlowKindPromotion,
		Services: []string{"pubsub.googleapis.com"}, Methods: []string{"Publish"}, Identities: []string{"sa@proj"},
		Direction: "egress", TTLSeconds: 3600,
	})
	require.NoError(t, err)
	_, err = svc.ApproveFlow(ctx, badFlow.ID, contracts.ApproveFlowRequest{Approver: "sec@ex.com"})
	require.NoError(t, err)

	cp.DryRunViolations[badFlow.ID] = true
	clk.Advance(301 * time.Second)
	promoted, err = svc.PromoteSoakedFlows(ctx, clk.Now())
	require.NoError(t, err)
	require.Equal(t, 0, promoted)

	revokedBad, err := svc.GetFlow(ctx, badFlow.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.FlowStateRevoked, revokedBad.State)
	require.True(t, cp.RevokedFlows[badFlow.ID])
}

func TestPartB_FullHCLJSONTerraform_And_PlanHashRollout(t *testing.T) {
	ctx := context.Background()
	regRepo := newMemoryRegistryAdapter()
	cp := newMemoryControlPlaneAdapter()
	settings := contracts.DefaultRegistrySettings()
	settings.TFStateBucket = "org-locked-tfstate"
	settings.TFStateKMSKey = "projects/sec/locations/us-central1/keyRings/tf/cryptoKeys/state"
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, settings)
	seedClassAndTypes(t, svc, "prod", []string{"us-central1"})

	devEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "billing", TypeRef: "typ-dev", Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)

	bundle, err := svc.BuildDownloadConfigBundle(ctx, devEnv.EnvUID)
	require.NoError(t, err)
	mainJSON := bundle.Files["main.tf.json"]
	var parsed map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(mainJSON), &parsed))
	require.Contains(t, string(parsed["terraform"]), "org-locked-tfstate")
	require.Contains(t, string(parsed["terraform"]), "projects/sec/locations/us-central1/keyRings/tf/cryptoKeys/state")
	require.Contains(t, string(parsed["resource"]), "google_project")
	require.Contains(t, string(parsed["resource"]), "google_compute_shared_vpc_service_project")
	require.Contains(t, string(parsed["resource"]), "google_project_iam_member")
	require.NotContains(t, string(parsed["resource"]), "google_project_iam_policy")

	prodEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "billing", TypeRef: "typ-prod", Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	promo, err := svc.CreatePromotion(ctx, prodEnv.EnvUID, contracts.CreatePromotionRequest{
		SourceEnv: devEnv.EnvUID, Digest: "sha256:0123456789abcdef", PlanHash: "ph-exact-99",
		Requester: "dev@ex.com", AttestationValid: true,
	})
	require.NoError(t, err)
	_, err = svc.ApprovePromotion(ctx, promo.ID, contracts.ApprovePromotionRequest{Approver: "lead@ex.com", PlanHash: "ph-exact-99"})
	require.NoError(t, err)
	rolled, err := svc.ExecutePromotionRollout(ctx, promo.ID, false)
	require.NoError(t, err)
	require.Equal(t, contracts.PromotionStateCompleted, rolled.State)
	require.Contains(t, cp.ExecutedPlanHashes, "ph-exact-99")

	mismatchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"b1","status":"SUCCESS","planHash":"ph-different"}`))
	}))
	defer mismatchSrv.Close()
	httpCP := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		CIRunnerBaseURL: mismatchSrv.URL, CloudBuildProjectID: "cb-proj", Endpoints: loadTestExternalEndpoints(t),
	})
	err = httpCP.ExecuteStepWithPlan(ctx, prodEnv.EnvUID, "apply", "ph-exact-99")
	require.Error(t, err)
	require.Contains(t, err.Error(), "plan_hash mismatch")
}

func TestPartB_AtomicIPAM_DataClassResidency_And_RegionalKMSGKE(t *testing.T) {
	ctx := context.Background()
	regRepo := newMemoryRegistryAdapter()
	cp := newMemoryControlPlaneAdapter()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "multi", []string{"us-central1", "us-east1", "europe-west1"})

	_, err := svc.PlanEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "payments", TypeRef: "typ-dev", Mode: contracts.EnvironmentModeCreate,
		Regions: []string{"us-central1"}, DataClasses: []string{"eu-pii"},
	})
	require.ErrorIs(t, err, rules.ErrDataClassRegionDeny)

	env1, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "payments", TypeRef: "typ-dev", Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	env2, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-2", AppRef: "orders", TypeRef: "typ-dev", Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, env1.SubnetCIDRs["us-central1"])
	require.NotEmpty(t, env2.SubnetCIDRs["us-central1"])
	require.NotEqual(t, env1.SubnetCIDRs["us-central1"], env2.SubnetCIDRs["us-central1"])
	require.NotEmpty(t, env1.KMSKeys["us-central1"])
	require.Equal(t, env1.SubnetCIDRs["us-central1"], cp.ProvisionedClusters[env1.EnvUID+":us-central1"])

	updated, err := svc.UpdateEnvironment(ctx, env1.EnvUID, contracts.UpdateEnvironmentRequest{AddRegions: []string{"us-east1"}})
	require.NoError(t, err)
	require.NotEmpty(t, updated.SubnetCIDRs["us-east1"])
	require.NotEmpty(t, updated.KMSKeys["us-east1"])
	require.Equal(t, updated.SubnetCIDRs["us-east1"], cp.ProvisionedClusters[updated.EnvUID+":us-east1"])
}

func TestPartB_AdoptionGCSState_And_ReAuditResumeHTTP(t *testing.T) {
	gcsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/storage/v1/b/"):
			_, _ = w.Write([]byte(`{"items":[{"name":"envs/legacy-proj-9/default.tfstate"}]}`))
		case strings.Contains(r.URL.Path, ":getIamPolicy"):
			_, _ = w.Write([]byte(`{"version":3,"bindings":[]}`))
		case strings.Contains(r.URL.Path, "/billingInfo"):
			_, _ = w.Write([]byte(`{"billingAccountName":"billingAccounts/bill-1"}`))
		case strings.Contains(r.URL.Path, "/projects/"):
			_, _ = w.Write([]byte(`{"parent":"folders/1"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer gcsSrv.Close()

	httpCP := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		ResourceManagerBaseURL: gcsSrv.URL, CloudBillingBaseURL: gcsSrv.URL,
		OrgPolicyBaseURL: gcsSrv.URL, AccessContextBaseURL: gcsSrv.URL, IAMDenyBaseURL: gcsSrv.URL,
		ComputeBaseURL: gcsSrv.URL, LoggingBaseURL: gcsSrv.URL,
		AssetInventoryBaseURL: gcsSrv.URL, IAMBaseURL: gcsSrv.URL, GCSBaseURL: gcsSrv.URL,
		TFStateBucket: "bucket-existing", Endpoints: loadTestExternalEndpoints(t),
	})
	audit, err := httpCP.AuditProject(context.Background(), "legacy-proj-9", "folders/1", "bill-1")
	require.NoError(t, err)
	require.True(t, audit.HasExistingTFState)

	ctx := context.Background()
	regRepo := newMemoryRegistryAdapter()
	cp := newMemoryControlPlaneAdapter()
	cp.AuditOverride = &contracts.AdoptionAuditInput{ParentFolderID: "folders/1", HasExistingTFState: true}
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "adopt-cls", []string{"us-central1"})

	blockedEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1", AppRef: "crm", TypeRef: "typ-dev", Mode: contracts.EnvironmentModeAdopt,
		Regions: []string{"us-central1"}, ExistingProjectIDs: map[string]string{"us-central1": "legacy-proj-9"},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateAdoptionBlocked, blockedEnv.State)
	require.Contains(t, blockedEnv.AuditFindings, "terraform:existing_state_conflict")

	cp.AuditOverride = nil
	router := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(svc), nil, middleware.NewIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPrefix+blockedEnv.EnvUID+constants.EndpointEnvReAuditSuffix, nil)
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Idempotency-Key", "idem-reaudit-1")
	rec := doMuxReq(mux, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var respWrap struct {
		Data contracts.Environment `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &respWrap))
	require.Equal(t, contracts.EnvironmentStateReady, respWrap.Data.State)
	require.Empty(t, respWrap.Data.AuditFindings)
}

func TestPartB_DNSAndIAPPreviewTeardownOrder(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/dns/v1/"):
			calls = append(calls, "dns_delete")
		case strings.Contains(r.URL.Path, ":getIamPolicy"):
			calls = append(calls, "iap_get")
			_, _ = w.Write([]byte(`{"version":3,"bindings":[{"role":"roles/iap.httpsResourceAccessor","members":["preview:prv-1"],"condition":{"title":"t","expression":"true"}}]}`))
			return
		case strings.Contains(r.URL.Path, ":setIamPolicy"):
			calls = append(calls, "iap_set")
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	httpCP := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		CloudDNSBaseURL: srv.URL, IAPBaseURL: srv.URL, CloudDNSProjectID: "edge-proj",
		CloudDNSZone: "preview-zone", IAPBackendService: "preview-be", Endpoints: loadTestExternalEndpoints(t),
	})
	require.NoError(t, httpCP.CleanupPreviewEdgeResources(context.Background(), contracts.EphemeralPreview{
		ID: "prv-1", DNSRecord: "pr-1.app.preview.internal",
	}))
	require.Equal(t, []string{"dns_delete", "iap_get", "iap_set"}, calls)

	ctx := context.Background()
	regRepo := newMemoryRegistryAdapter()
	cp := newMemoryControlPlaneAdapter()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "ephemeral", []string{"us-central1"})

	prv, err := svc.CreatePreview(ctx, contracts.CreatePreviewRequest{
		TenantRef: "t-1", AppRef: "web", TypeRef: "typ-dev", PRRef: "pr-42", TTLSeconds: 600,
	})
	require.NoError(t, err)
	cp.ExecutedSteps = nil

	retired, err := svc.DeletePreview(ctx, prv.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateRetired, retired.State)
	require.True(t, cp.CleanedPreviewEdge[prv.ID])
	require.NotEmpty(t, cp.ExecutedSteps)
}
