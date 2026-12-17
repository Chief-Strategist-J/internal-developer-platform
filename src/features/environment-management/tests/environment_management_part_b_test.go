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
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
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
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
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
	sfx := testSuffix(t)
	t.Helper()
	ctx := platformCtx()
	ttl := int64(3600)
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: classID, Name: classID, FolderID: "folders/1", AllowedRegions: regions,
		PerimeterID: "perim-1", TFStateBucket: "tfstate-" + classID,
		SharedVPCHostByRegion: map[string]string{regions[0]: "host-net-proj"},
		TTLMaxSeconds:         &ttl, GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-dev" + sfx, Name: "dev" + sfx, ClassRef: classID})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{ID: "typ-prod" + sfx, Name: "prod" + sfx, ClassRef: classID, PromotionFrom: []string{"dev" + sfx}})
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
	sfx := testSuffix(t)
	ctx := tenantCtx("t-1" + sfx)
	clk := &stepClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	settings := contracts.DefaultRegistrySettings()
	settings.PerimeterSoakSeconds = 300
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, clk, adapters.UUIDGenerator{}, settings)
	seedClassAndTypes(t, svc, "nonprod"+sfx, []string{"us-central1"})

	devEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "app-1", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	prodEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "app-1", TypeRef: "typ-prod" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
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
	sfx := testSuffix(t)
	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	settings := contracts.DefaultRegistrySettings()
	settings.TFStateBucket = "org-locked-tfstate"
	settings.TFStateKMSKey = "projects/sec/locations/us-central1/keyRings/tf/cryptoKeys/state"
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, settings)
	seedClassAndTypes(t, svc, "prod"+sfx, []string{"us-central1"})
	_, err := svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "prod" + sfx, Name: "prod" + sfx, FolderID: "folders/1", AllowedRegions: []string{"us-central1"},
		PerimeterID: "perim-1", SharedVPCHostByRegion: map[string]string{"us-central1": "host-net-proj"},
		GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)

	devEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "billing", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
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
		TenantRef: "t-1" + sfx, AppRef: "billing", TypeRef: "typ-prod" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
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
	sfx := testSuffix(t)
	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "multi", []string{"us-central1", "us-east1", "europe-west1"})

	_, err := svc.PlanEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "payments", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate,
		Regions: []string{"us-central1"}, DataClasses: []string{"eu-pii"},
	})
	require.ErrorIs(t, err, rules.ErrDataClassRegionDeny)

	env1, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "payments", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	env2, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-2" + sfx, AppRef: "orders", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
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
	sfx := testSuffix(t)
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
	audit, err := httpCP.AuditProject(platformCtx(), "legacy-proj-9"+sfx, "folders/1", "bill-1")
	require.NoError(t, err)
	require.True(t, audit.HasExistingTFState)

	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	cp.AuditOverride = &contracts.AdoptionAuditInput{ParentFolderID: "folders/1", HasExistingTFState: true}
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "adopt-cls", []string{"us-central1"})

	blockedEnv, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-1" + sfx, AppRef: "crm", TypeRef: "typ-dev" + sfx, Mode: contracts.EnvironmentModeAdopt,
		Regions: []string{"us-central1"}, ExistingProjectIDs: map[string]string{"us-central1": "legacy-proj-9" + sfx},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateAdoptionBlocked, blockedEnv.State)
	require.Contains(t, blockedEnv.AuditFindings, "terraform:existing_state_conflict")

	cp.AuditOverride = nil
	router := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(svc), nil, middlewaretest.NewMemoryIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsPrefix+blockedEnv.EnvUID+constants.EndpointEnvReAuditSuffix, nil)
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Idempotency-Key", "idem-reaudit-1")
	req.Header.Set("X-Tenant-Id", blockedEnv.TenantRef)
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
	sfx := testSuffix(t)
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
		CloudDNSZone: "preview-zone" + sfx, IAPBackendService: "preview-be" + sfx, Endpoints: loadTestExternalEndpoints(t),
	})
	require.NoError(t, httpCP.CleanupPreviewEdgeResources(platformCtx(), contracts.EphemeralPreview{
		ID: "prv-1" + sfx, DNSRecord: "pr-1.app.preview.internal",
	}))
	require.Equal(t, []string{"dns_delete", "iap_get", "iap_set"}, calls)

	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "ephemeral", []string{"us-central1"})

	prv, err := svc.CreatePreview(ctx, contracts.CreatePreviewRequest{
		TenantRef: "t-1" + sfx, AppRef: "web", TypeRef: "typ-dev" + sfx, PRRef: "pr-42", TTLSeconds: 600,
	})
	require.NoError(t, err)
	cp.ExecutedSteps = nil

	retired, err := svc.DeletePreview(ctx, prv.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateRetired, retired.State)
	require.True(t, cp.CleanedPreviewEdge[prv.ID])
	require.NotEmpty(t, cp.ExecutedSteps)
}

func generateTestRSAPEM(t *testing.T) (string, *rsa.PublicKey) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	block := &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)}
	return string(pem.EncodeToMemory(block)), &priv.PublicKey
}

func TestPartC_HeadlessGitHubApp_JWTExchangeAndCaching(t *testing.T) {
	pemKey, _ := generateTestRSAPEM(t)
	exchanges := 0
	var prTokens []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/app/installations/999/access_tokens":
			exchanges++
			require.Equal(t, "application/vnd.github+json", r.Header.Get("Accept"))
			authHdr := r.Header.Get("Authorization")
			require.True(t, strings.HasPrefix(authHdr, "Bearer eyJ"))
			_, _ = w.Write([]byte(`{"token":"ghs_install_tok_1","expires_at":"2099-01-01T00:00:00Z"}`))
		case strings.Contains(r.URL.Path, "/git/ref/"):
			prTokens = append(prTokens, r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"object":{"sha":"base-sha-1"}}`))
		case strings.Contains(r.URL.Path, "/git/refs"):
			prTokens = append(prTokens, r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"ref":"refs/heads/feat/x"}`))
		case strings.Contains(r.URL.Path, "/contents/"):
			prTokens = append(prTokens, r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"commit":{"sha":"commit-1"}}`))
		case strings.Contains(r.URL.Path, "/pulls"):
			prTokens = append(prTokens, r.Header.Get("Authorization"))
			_, _ = w.Write([]byte(`{"html_url":"https://github.com/org/gitops/pull/101"}`))
		}
	}))
	defer srv.Close()

	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		GitHostBaseURL: srv.URL, GitProvider: "github", GitHubOwner: "org", GitHubRepo: "gitops",
		GitHubBaseBranch: "main", GitHubAppID: "123456", GitHubAppInstallationID: "999",
		GitHubAppPrivateKeyPEM: pemKey, BearerToken: "should-not-be-sent",
		Endpoints: loadTestExternalEndpoints(t), Timeout: 2 * time.Second,
	})
	url1, err := cp.CommitTerraformAndOpenPR(context.Background(), "env-a", "feat/a", `{"ok":1}`)
	require.NoError(t, err)
	require.Contains(t, url1, "/pull/101")
	url2, err := cp.CommitTerraformAndOpenPR(context.Background(), "env-b", "feat/b", `{"ok":2}`)
	require.NoError(t, err)
	require.Contains(t, url2, "/pull/101")
	require.Equal(t, 1, exchanges)
	require.Len(t, prTokens, 8)
	for _, h := range prTokens {
		require.Equal(t, "Bearer ghs_install_tok_1", h)
	}
}

func TestPartC_GCPBootstrapAPI_DualAndNineRoleETagRetry(t *testing.T) {
	sfx := testSuffix(t)
	createdSAs := map[string]bool{"sa-env-provisioner@ctrl-proj.iam.gserviceaccount.com": true}
	folderSetAttempts := 0
	var grantedFolderBindings []string
	var tokenCreatorTargets []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/ctrl-proj/serviceAccounts":
			var body struct {
				AccountID string `json:"accountId"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			email := body.AccountID + "@ctrl-proj.iam.gserviceaccount.com"
			if createdSAs[email] {
				w.WriteHeader(http.StatusConflict)
				return
			}
			createdSAs[email] = true
			_, _ = w.Write([]byte(`{"email":"` + email + `"}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/v1/projects/ctrl-proj/serviceAccounts/"):
			_, _ = w.Write([]byte(`{"email":"` + strings.Split(r.URL.Path, "serviceAccounts/")[1] + `"}`))
		case strings.Contains(r.URL.Path, "/v3/folders/901:getIamPolicy"):
			_, _ = w.Write([]byte(`{"version":3,"etag":"f1","bindings":[]}`))
		case strings.Contains(r.URL.Path, "/v3/folders/901:setIamPolicy"):
			folderSetAttempts++
			if folderSetAttempts == 1 {
				w.WriteHeader(http.StatusConflict)
				return
			}
			var p struct {
				Policy struct {
					Bindings []struct {
						Role string `json:"role"`
					} `json:"bindings"`
				} `json:"policy"`
			}
			_ = json.NewDecoder(r.Body).Decode(&p)
			for _, b := range p.Policy.Bindings {
				grantedFolderBindings = append(grantedFolderBindings, b.Role)
			}
			_, _ = w.Write([]byte(`{"version":3,"etag":"f2"}`))
		case strings.Contains(r.URL.Path, ":getIamPolicy"):
			_, _ = w.Write([]byte(`{"version":3,"etag":"s1","bindings":[]}`))
		case strings.Contains(r.URL.Path, ":setIamPolicy"):
			tokenCreatorTargets = append(tokenCreatorTargets, r.URL.Path)
			_, _ = w.Write([]byte(`{"version":3,"etag":"s2"}`))
		}
	}))
	defer srv.Close()

	appCfg, cfgErr := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, cfgErr)
	bootProfiles := make(map[string][]contracts.BootstrapSAProfile, len(appCfg.EnvironmentManagement.BootstrapProfiles))
	for k, list := range appCfg.EnvironmentManagement.BootstrapProfiles {
		for _, item := range list {
			bootProfiles[k] = append(bootProfiles[k], contracts.BootstrapSAProfile{
				AccountID: item.AccountID, DisplayName: item.DisplayName, Roles: item.Roles, RoleKeys: item.RoleKeys,
			})
		}
	}
	httpCP := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		IAMBaseURL: srv.URL, ResourceManagerBaseURL: srv.URL,
		BearerToken: "adc-admin-tok", BootstrapProfiles: bootProfiles, Endpoints: loadTestExternalEndpoints(t),
	})
	svc := service.NewEnvironmentRegistryServiceWithDeps(newPostgresRegistry(t), httpCP, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	router := restv1.NewEnvironmentManagementRouter(nil, restv1.NewEnvironmentRegistryHandler(svc), nil, middlewaretest.NewMemoryIdempotencyMiddleware())
	mux := http.NewServeMux()
	router.RegisterRoutes(mux)

	reqBody := `{"project_id":"ctrl-proj","target_folder_or_org":"folders/901","runtime_sa":"sa-env-mgmt-runtime@ctrl-proj.iam.gserviceaccount.com","topology":"dual"}`
	req := httptest.NewRequest(http.MethodPost, constants.EndpointEnvironmentsBootstrapGCP, strings.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set("Idempotency-Key", "idem-boot-1")
	req.Header.Set("X-Tenant-Id", "tenant-boot"+sfx)
	rec := doMuxReq(mux, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var respWrap struct {
		Data contracts.BootstrapGCPResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &respWrap))
	require.Len(t, respWrap.Data.Accounts, 2)
	require.Equal(t, "CREATED", respWrap.Data.Accounts[0].Status)
	require.Equal(t, "EXISTS", respWrap.Data.Accounts[1].Status)
	require.Len(t, respWrap.Data.ServiceAccountsMap, 9)
	require.Contains(t, grantedFolderBindings, "roles/viewer")
	require.Contains(t, grantedFolderBindings, "roles/cloudkms.admin")
	require.Len(t, tokenCreatorTargets, 2)

	nineRes, err := svc.BootstrapGCPControlPlane(platformCtx(), contracts.BootstrapGCPRequest{
		ProjectID: "ctrl-proj", TargetFolderOrOrg: "folders/901",
		RuntimeSA: "sa-env-mgmt-runtime@ctrl-proj.iam.gserviceaccount.com", Topology: "nine_role", DryRun: true,
	})
	require.NoError(t, err)
	require.Len(t, nineRes.Accounts, 9)
	require.Equal(t, "PLANNED", nineRes.Accounts[0].Status)
	require.Len(t, nineRes.ServiceAccountsMap, 9)
}

func TestPartD_RealHCLJSON_KMSEncryptionKey_SavedPlanHash_And_AdoptGuard(t *testing.T) {
	sfx := testSuffix(t)
	ctx := platformCtx()
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())

	_, err := rules.RenderTerraformConfigWithSettings(contracts.Environment{EnvUID: "e1", Regions: []string{"us-central1"}, ProjectIDs: map[string]string{"us-central1": "p1"}}, contracts.EnvironmentClass{}, nil, contracts.DefaultRegistrySettings())
	require.ErrorIs(t, err, rules.ErrTerraformStateBucketMissing)

	_, err = svc.UpsertEnvClass(ctx, contracts.EnvironmentClass{
		ID: "cls-hcl" + sfx, Name: "prod" + sfx, FolderID: "folders/hcl", AllowedRegions: []string{"us-central1"},
		PerimeterID: "perim-hcl", SharedVPCHostByRegion: map[string]string{"us-central1": "host-vpc-1"},
		TFStateBucket: "org-strict-state-bucket",
		TFStateKMSKeyByRegion: map[string]string{
			"us-central1": "projects/sec/locations/us-central1/keyRings/tf/cryptoKeys/state-cmek",
		},
		GuardrailBundleVersion: "v1",
	})
	require.NoError(t, err)
	_, err = svc.UpsertEnvType(ctx, contracts.EnvironmentType{
		ID: "typ-hcl" + sfx, Name: "prod" + sfx, ClassRef: "cls-hcl" + sfx, RequiredAPIs: []string{"spanner.googleapis.com"},
	})
	require.NoError(t, err)

	env, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-hcl", AppRef: "ledger", TypeRef: "typ-hcl" + sfx, Mode: contracts.EnvironmentModeCreate, Regions: []string{"us-central1"},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateReady, env.State)

	prJSON := cp.CommittedPRs[env.TerraformStack]
	var prDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(prJSON), &prDoc))
	require.Contains(t, prDoc, "terraform")
	require.Contains(t, prDoc, "resource")
	require.NotContains(t, prDoc, "stack_name")
	require.NotContains(t, prDoc, "env_uid")
	require.NotContains(t, prDoc, "active_flow_count")

	tfBlock := prDoc["terraform"].(map[string]any)["backend"].(map[string]any)["gcs"].(map[string]any)
	require.Equal(t, "org-strict-state-bucket", tfBlock["bucket"])
	require.Equal(t, "envs/"+env.EnvUID, tfBlock["prefix"])
	require.Equal(t, "projects/sec/locations/us-central1/keyRings/tf/cryptoKeys/state-cmek", tfBlock["kms_encryption_key"])

	resMap := prDoc["resource"].(map[string]any)
	svcMap := resMap["google_project_service"].(map[string]any)
	require.GreaterOrEqual(t, len(svcMap), len(contracts.DefaultRequiredGCPAPIs)+1)
	require.Contains(t, svcMap, "env_us_central1_spanner_googleapis_com")
	require.Contains(t, svcMap, "env_us_central1_container_googleapis_com")
	require.Contains(t, svcMap, "env_us_central1_cloudbilling_googleapis_com")

	op, err := regRepo.GetOperationByKey(ctx, "env-create:"+env.EnvUID)
	require.NoError(t, err)
	require.Equal(t, "sha256:tfplan-"+env.EnvUID, op.PlanHash)
	require.Contains(t, cp.ExecutedPlanHashes, op.PlanHash)

	cp.AdoptPlanJSON = `{"resource_changes":[{"address":"google_project.env_us_central1","type":"google_project","change":{"actions":["delete","create"]}}]}`
	blockedAdopt, err := svc.CreateOrAdoptEnvironment(ctx, contracts.CreateEnvironmentRequest{
		TenantRef: "t-hcl", AppRef: "legacy", TypeRef: "typ-hcl" + sfx, Mode: contracts.EnvironmentModeAdopt,
		Regions: []string{"us-central1"}, ExistingProjectIDs: map[string]string{"us-central1": "legacy-hcl-proj"},
	})
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateFailedNeedsHuman, blockedAdopt.State)
	require.NotEmpty(t, blockedAdopt.AuditFindings)

	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"cb-1","status":"SUCCESS","planJson":"{\"resource_changes\":[{\"address\":\"google_sql_database_instance.db\",\"change\":{\"actions\":[\"delete\"]}}]}"}`))
	}))
	defer httpSrv.Close()
	httpCP := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		CIRunnerBaseURL: httpSrv.URL, CloudBuildProjectID: "cb-proj", Endpoints: loadTestExternalEndpoints(t),
	})
	_, httpErr := httpCP.ExecuteTerraformPlanStep(ctx, "env-x", "adopt")
	require.Error(t, httpErr)
	require.Contains(t, httpErr.Error(), "delete/replace")
}

func TestDeletePreviewResumesTeardownLeftInTearingDown(t *testing.T) {
	sfx := testSuffix(t)
	ctx := tenantCtx("t-1" + sfx)
	regRepo := newPostgresRegistry(t)
	cp := newControlPlaneDouble()
	svc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, contracts.DefaultRegistrySettings())
	seedClassAndTypes(t, svc, "ephemeral"+sfx, []string{"us-central1"})
	prv, err := svc.CreatePreview(ctx, contracts.CreatePreviewRequest{
		TenantRef: "t-1" + sfx, AppRef: "web", TypeRef: "typ-dev" + sfx, PRRef: "pr-43", TTLSeconds: 600,
	})
	require.NoError(t, err)
	stuck := prv
	stuck.State = contracts.EnvironmentStateTearingDown
	require.NoError(t, regRepo.SavePreview(ctx, stuck))

	reaped, err := svc.ReapExpiredPreviews(ctx, prv.ReapAt.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, 1, reaped)
	got, err := regRepo.GetPreview(ctx, prv.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.EnvironmentStateRetired, got.State)
}
