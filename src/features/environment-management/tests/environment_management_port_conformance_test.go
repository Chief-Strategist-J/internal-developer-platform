/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT PORT CONFORMANCE TESTS (V.3 role 14, I-110)

 1. Purpose:
    - Runs identical conformance assertions against MemoryRegistryAdapter (and PostgresRegistryAdapter
    when DATABASE_URL is configured) plus failure-injection tests for ControlPlaneHTTPAdapter and
    GCPHTTPProvisionerAdapter (I-146 redirect block, I-147 4 MiB body cap, I-15 kill switch).
 2. Invariants:
    - Zero inline comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	infradb "internal-developer-platform/src/infra/db"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sfake "k8s.io/client-go/kubernetes/fake"

	envmgmt "internal-developer-platform/src/features/environment-management"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

func runRegistryConformanceSuite(t *testing.T, repo ports.EnvironmentRegistryRepositoryPort, suffix string) {
	t.Helper()
	ctx := infradb.WithTenantScope(context.Background(), "tenant-conf-"+suffix)
	now := time.Now().UTC().Truncate(time.Second)
	ttlMax := int64(3600)

	cls := contracts.EnvironmentClass{
		ID:                     "cls-" + suffix,
		Name:                   "nonprod-" + suffix,
		FolderID:               "folders/901",
		AllowedRegions:         []string{"us-central1"},
		PerimeterID:            "p-" + suffix,
		SharedVPCHostByRegion:  map[string]string{"us-central1": "host-proj"},
		ApproverRoles:          []string{"platform-approver"},
		GuardrailBundleVersion: "v1",
		MaxQuotaPerTenant:      5,
		Version:                1,
		EffectiveFrom:          now,
		CreatedAt:              now,
		UpdatedAt:              now,
	}
	require.NoError(t, repo.UpsertEnvClass(ctx, cls))
	gotCls, err := repo.GetEnvClass(ctx, cls.ID)
	require.NoError(t, err)
	require.Equal(t, cls.Name, gotCls.Name)

	typ := contracts.EnvironmentType{
		ID:            "typ-" + suffix,
		Name:          "dev-" + suffix,
		ClassRef:      cls.ID,
		PromotionFrom: []string{},
		Gates:         []string{"unit"},
		Version:       1,
		EffectiveFrom: now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	require.NoError(t, repo.UpsertEnvType(ctx, typ))

	env := contracts.Environment{
		EnvUID:     "env-" + suffix,
		TenantRef:  "tenant-conf-" + suffix,
		AppRef:     "app-1",
		TypeRef:    typ.ID,
		ClassRef:   cls.ID,
		Mode:       contracts.EnvironmentModeCreate,
		Regions:    []string{"us-central1"},
		ProjectIDs: map[string]string{"us-central1": "nonprod-abc123"},
		Identities: map[string]string{"workload": "sa@proj"},
		State:      contracts.EnvironmentStateReady,
		Version:    1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, repo.SaveEnvironment(ctx, env))
	cnt, err := repo.CountActiveEnvironmentsByTenantClass(ctx, env.TenantRef, cls.ID)
	require.NoError(t, err)
	require.Equal(t, 1, cnt)

	require.NoError(t, repo.RetireProjectID(ctx, "nonprod-abc123", now))
	retired, err := repo.IsProjectIDRetired(ctx, "nonprod-abc123")
	require.NoError(t, err)
	require.True(t, retired)

	require.NoError(t, repo.SaveOperation(ctx, contracts.OperationLedgerEntry{
		ID:             "op-" + suffix,
		EnvUID:         env.EnvUID,
		TenantRef:      env.TenantRef,
		IdempotencyKey: "key-" + suffix,
		OperationType:  "create",
		Step:           "verify",
		Status:         "READY",
		CreatedAt:      now,
		UpdatedAt:      now,
	}))
	op, err := repo.GetOperationByKey(ctx, "key-"+suffix)
	require.NoError(t, err)
	require.Equal(t, "READY", op.Status)

	require.NoError(t, repo.AppendOutbox(ctx, contracts.OutboxEvent{
		ID:               "ev-" + suffix,
		AggregateType:    "environment",
		AggregateID:      env.EnvUID,
		AggregateVersion: 1,
		EventType:        "environment-management.environment.provisioned.v1",
		SchemaVersion:    "v1",
		Payload:          `{"env_uid":"` + env.EnvUID + `"}`,
		Headers:          map[string]string{"tenant_id": env.TenantRef},
		OccurredAt:       now,
	}))

	pr := contracts.EphemeralPreview{
		ID:         "prv-" + suffix,
		TenantRef:  env.TenantRef,
		AppRef:     "app-1",
		PRRef:      "pr-1",
		EnvUID:     env.EnvUID,
		TTLSeconds: ttlMax,
		ReapAt:     now.Add(-time.Minute),
		State:      contracts.EnvironmentStateReady,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, repo.SavePreview(ctx, pr))
	gotPr, err := repo.GetPreviewByKey(ctx, env.TenantRef, "app-1", "pr-1")
	require.NoError(t, err)
	require.Equal(t, pr.ID, gotPr.ID)

	pending, err := repo.ListPendingOutbox(ctx, 10)
	require.NoError(t, err)
	require.NotEmpty(t, pending)
	require.NoError(t, repo.MarkOutboxPublished(ctx, pending[0].ID, now))
}

func TestEnvironmentManagementPortConformance_MemoryAndPostgres(t *testing.T) {
	runRegistryConformanceSuite(t, newMemoryRegistryAdapter(), "mem")

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return
	}
	db, err := sql.Open("postgres", dbURL)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	runRegistryConformanceSuite(t, adapters.NewPostgresRegistryAdapter(db), "pg-"+time.Now().Format("150405"))
}

func loadTestExternalEndpoints(t *testing.T) map[string]string {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	require.NoError(t, err)
	eps := cfg.Endpoints.External["environment_management"]
	require.NotEmpty(t, eps)
	return eps
}

func TestControlPlaneHTTPAdapter_FailureInjectionAndKillSwitch(t *testing.T) {
	eps := loadTestExternalEndpoints(t)
	oversizedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 4*1024*1024+16)))
	}))
	defer oversizedSrv.Close()

	cpOver := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		STSBaseURL: oversizedSrv.URL, Endpoints: eps, Timeout: 2 * time.Second,
	})
	_, err := cpOver.ExchangeSTSToken(context.Background(), "aud", "jwt")
	require.Error(t, err)
	require.Contains(t, err.Error(), "4 MiB")

	cpOK := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		GitHostBaseURL: oversizedSrv.URL, Endpoints: eps, Timeout: 2 * time.Second,
	})
	cpOK.SetDisabled(true)
	_, err = cpOK.CommitTerraformAndOpenPR(context.Background(), "env-1", "feat/env-1", "{}")
	require.Error(t, err)
	require.Contains(t, err.Error(), "kill switch")
}

func TestControlPlaneHTTPAdapter_PostureAndAuditParsing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(postureAndAuditMockMux))
	defer srv.Close()
	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		OrgPolicyBaseURL: srv.URL, AccessContextBaseURL: srv.URL,
		ResourceManagerBaseURL: srv.URL, CloudBillingBaseURL: srv.URL,
		IAMDenyBaseURL: srv.URL, ComputeBaseURL: srv.URL, LoggingBaseURL: srv.URL,
		AssetInventoryBaseURL: srv.URL, IAMBaseURL: srv.URL,
		Endpoints: loadTestExternalEndpoints(t), Timeout: 2 * time.Second,
	})
	posture, err := cp.VerifyPosture(context.Background(), "p-1", "ap-1", "perm-1")
	require.NoError(t, err)
	require.False(t, posture.OrgPoliciesValid)
	require.False(t, posture.PerimeterEnforced)
	require.False(t, posture.BillingLinked)
	require.False(t, posture.DenyPoliciesValid)
	require.False(t, posture.SharedVPCAttached)
	require.False(t, posture.AuditSinksActive)
	require.True(t, posture.HasExternalIPs)
	audit, err := cp.AuditProject(context.Background(), "p-1", "folders/1", "ba-1")
	require.NoError(t, err)
	require.Equal(t, "folders/999", audit.ParentFolderID)
	require.Contains(t, audit.DirectUserBindings, "user:bob@ex.com")
	require.Contains(t, audit.PrimitiveRoleBindings, "roles/owner")
	require.Contains(t, audit.ExternalIPs, "//compute.googleapis.com/projects/p-1/addresses/ext-1")
	require.Contains(t, audit.PublicEndpoints, "//run.googleapis.com/projects/p-1/services/pub-1")
	require.Contains(t, audit.ServiceAccountKeys, "projects/p-1/serviceAccounts/sa@p-1/keys/k1")
}

func postureAndAuditMockMux(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.Contains(r.URL.Path, "resourceLocations"), strings.Contains(r.URL.Path, "vmExternalIpAccess"):
		_, _ = w.Write([]byte(`{"spec":{"rules":[{"enforce":false}]}}`))
	case strings.Contains(r.URL.Path, "servicePerimeters"):
		_, _ = w.Write([]byte(`{"useExplicitDryRunSpec":true,"status":{"resources":[]}}`))
	case strings.Contains(r.URL.Path, "denypolicies"):
		_, _ = w.Write([]byte(`{"policies":[]}`))
	case strings.Contains(r.URL.Path, "getXpnHost"):
		_, _ = w.Write([]byte(`{"name":""}`))
	case strings.Contains(r.URL.Path, "/sinks"):
		_, _ = w.Write([]byte(`{"sinks":[]}`))
	case strings.Contains(r.URL.Path, "disableServiceAccountKeyCreation"):
		_, _ = w.Write([]byte(`{"spec":{"rules":[{"enforce":true}]}}`))
	case strings.Contains(r.URL.Path, ":searchAllResources"):
		_, _ = w.Write([]byte(`{"results":[{"name":"//compute.googleapis.com/projects/p-1/addresses/ext-1","assetType":"compute.googleapis.com/Address"},{"name":"//run.googleapis.com/projects/p-1/services/pub-1","assetType":"run.googleapis.com/Service"}]}`))
	case strings.Contains(r.URL.Path, "/serviceAccounts/") && strings.HasSuffix(r.URL.Path, "/keys"):
		_, _ = w.Write([]byte(`{"keys":[{"name":"projects/p-1/serviceAccounts/sa@p-1/keys/k1"}]}`))
	case strings.HasSuffix(r.URL.Path, "/serviceAccounts"):
		_, _ = w.Write([]byte(`{"accounts":[{"name":"projects/p-1/serviceAccounts/sa@p-1","email":"sa@p-1"}]}`))
	case strings.Contains(r.URL.Path, ":getIamPolicy"):
		_, _ = w.Write([]byte(`{"etag":"e1","bindings":[{"role":"roles/owner","members":["user:bob@ex.com"]}]}`))
	case strings.Contains(r.URL.Path, "billingInfo"):
		_, _ = w.Write([]byte(`{"billingAccountName":"billingAccounts/ba-1","billingEnabled":false}`))
	default:
		_, _ = w.Write([]byte(`{"state":"ACTIVE","parent":"folders/999"}`))
	}
}

func TestControlPlaneHTTPAdapter_Fail503AndIAMFlowETagRetry(t *testing.T) {
	eps := loadTestExternalEndpoints(t)
	unconfigured := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		Endpoints: eps, Timeout: time.Second,
	})
	_, err := unconfigured.VerifyPosture(context.Background(), "p-1", "ap-1", "perm-1")
	require.Error(t, err)
	require.Contains(t, err.Error(), "fail-closed")

	missingEps := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		OrgPolicyBaseURL: "https://example.invalid", Timeout: time.Second,
	})
	_, epErr := missingEps.VerifyPosture(context.Background(), "p-1", "ap-1", "perm-1")
	require.Error(t, epErr)
	require.Contains(t, epErr.Error(), "config/endpoints.yaml")

	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":getIamPolicy") {
			_, _ = w.Write([]byte(`{"version":3,"etag":"et-1","bindings":[]}`))
			return
		}
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		_, _ = w.Write([]byte(`{"version":3,"etag":"et-2"}`))
	}))
	defer srv.Close()
	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		ResourceManagerBaseURL: srv.URL, Endpoints: eps, Timeout: 2 * time.Second,
	})
	err = cp.UpsertAdditiveIAMBinding(context.Background(), "p-1", "serviceAccount:sa@p.iam", "roles/viewer", "request.time < timestamp('2030-01-01T00:00:00Z')")
	require.NoError(t, err)
	require.Equal(t, 2, attempts)
}

func TestControlPlaneHTTPAdapter_GitHub_GitLab_And_CloudBuild(t *testing.T) {
	eps := loadTestExternalEndpoints(t)
	srv := httptest.NewServer(http.HandlerFunc(gitAndCloudBuildMockMux))
	defer srv.Close()
	gh := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		GitHostBaseURL: srv.URL, CIRunnerBaseURL: srv.URL, GitProvider: "github",
		GitHubOwner: "acme", GitHubRepo: "idp-infra", CloudBuildProjectID: "cb-proj", Endpoints: eps, Timeout: 2 * time.Second,
	})
	prURL, err := gh.CommitTerraformAndOpenPR(context.Background(), "env-1", "feat/env-1", `{"resource":{}}`)
	require.NoError(t, err)
	require.Equal(t, "https://github.com/acme/idp-infra/pull/7", prURL)

	gl := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		GitHostBaseURL: srv.URL, GitProvider: "gitlab", GitLabProjectID: "group/idp-infra", Endpoints: eps, Timeout: 2 * time.Second,
	})
	mrURL, err := gl.CommitTerraformAndOpenPR(context.Background(), "env-1", "feat/env-1", `{"resource":{}}`)
	require.NoError(t, err)
	require.Equal(t, "https://gitlab.example.com/group/idp-infra/-/merge_requests/9", mrURL)

	require.NoError(t, gh.ExecuteStep(context.Background(), "env-1", "apply"))
	drift, err := gh.TriggerTerraformDrift(context.Background(), "env-1")
	require.NoError(t, err)
	require.True(t, drift.DriftDetected)
	require.Equal(t, 2, drift.ExitCode)
}

func gitAndCloudBuildMockMux(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.Contains(r.URL.Path, "/git/ref/heads/"):
		_, _ = w.Write([]byte(`{"object":{"sha":"base-sha-1"}}`))
	case strings.HasSuffix(r.URL.Path, "/git/refs"):
		_, _ = w.Write([]byte(`{"ref":"refs/heads/feat/env-1"}`))
	case strings.Contains(r.URL.Path, "/contents/"):
		_, _ = w.Write([]byte(`{"content":{"sha":"blob-1"}}`))
	case strings.HasSuffix(r.URL.Path, "/pulls"):
		_, _ = w.Write([]byte(`{"html_url":"https://github.com/acme/idp-infra/pull/7"}`))
	case strings.HasSuffix(r.URL.Path, "/repository/commits"):
		_, _ = w.Write([]byte(`{"id":"gl-sha-1"}`))
	case strings.HasSuffix(r.URL.Path, "/merge_requests"):
		_, _ = w.Write([]byte(`{"web_url":"https://gitlab.example.com/group/idp-infra/-/merge_requests/9"}`))
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/builds"):
		_, _ = w.Write([]byte(`{"metadata":{"build":{"id":"bld-1","status":"WORKING"}}}`))
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/builds/bld-1"):
		_, _ = w.Write([]byte(`{"id":"bld-1","status":"SUCCESS","exitCode":2,"findings":["drift_resource"]}`))
	}
}

func TestControlPlaneHTTPAdapter_Flow3Layer_AndFailBoot(t *testing.T) {
	fakeCS := k8sfake.NewSimpleClientset()
	argoSynced := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, ":getIamPolicy"):
			_, _ = w.Write([]byte(`{"version":3,"etag":"e1","bindings":[]}`))
		case strings.Contains(r.URL.Path, "/sync"):
			argoSynced = true
			_, _ = w.Write([]byte(`{"status":{"sync":{"status":"Synced"}}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	k8sClient := kubernetes.NewKubernetesClient(fakeCS, resilience.DefaultResilienceConfig())
	argoClient := argocd.NewArgoCDClient(argocd.ArgoCDClientConfig{BaseURL: srv.URL, AuthToken: "t"}, resilience.DefaultResilienceConfig())
	cp := adapters.NewControlPlaneHTTPAdapter(adapters.ControlPlaneHTTPConfig{
		AccessContextBaseURL: srv.URL, ResourceManagerBaseURL: srv.URL,
		Endpoints: loadTestExternalEndpoints(t), K8sClient: k8sClient, ArgoClient: argoClient, Timeout: 2 * time.Second,
	})
	flow := contracts.CrossEnvFlow{
		ID: "f-3layer", SourceEnv: "dev-env", TargetEnv: "prod-env",
		Identities: []string{"serviceAccount:app@dev.iam"}, ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	require.NoError(t, cp.ApplyFlowControls(context.Background(), flow, "ap-1"))
	require.True(t, argoSynced)
	np, err := fakeCS.NetworkingV1().NetworkPolicies("prod-env").Get(context.Background(), "flow-f-3layer", metav1.GetOptions{})
	require.NoError(t, err)
	require.Equal(t, "f-3layer", np.Labels["flow-id"])
	require.NoError(t, cp.RevokeFlowControls(context.Background(), flow, "ap-1"))
	_, err = fakeCS.NetworkingV1().NetworkPolicies("prod-env").Get(context.Background(), "flow-f-3layer", metav1.GetOptions{})
	require.Error(t, err)

	_, bootErr := envmgmt.BuildModuleWithError(envmgmt.ModuleDeps{
		ProjectRepo: newMemoryRepositoryAdapter(), RegistryRepo: newMemoryRegistryAdapter(),
		Config: &config.AppConfig{EnvironmentManagement: config.EnvironmentManagementConfig{ControlPlaneFailMode: "fail_boot"}},
	})
	require.Error(t, bootErr)
	require.Contains(t, bootErr.Error(), "fail_boot")
}

func TestGCPHTTPProvisioner_LROAndIAMETagRetry(t *testing.T) {
	iamAttempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v3/projects":
			_, _ = w.Write([]byte(`{"name":"operations/cp.1","done":false}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v3/operations/cp.1":
			_, _ = w.Write([]byte(`{"name":"operations/cp.1","done":true}`))
		case strings.HasSuffix(r.URL.Path, ":getIamPolicy"):
			_, _ = w.Write([]byte(`{"version":3,"etag":"etag-1","bindings":[]}`))
		case strings.HasSuffix(r.URL.Path, ":setIamPolicy"):
			iamAttempts++
			if iamAttempts == 1 {
				w.WriteHeader(http.StatusConflict)
				return
			}
			_, _ = w.Write([]byte(`{"version":3,"etag":"etag-2"}`))
		}
	}))
	defer srv.Close()
	gcp := adapters.NewGCPHTTPProvisionerAdapter(srv.URL, srv.URL, srv.URL, "tok", 2*time.Second)
	gcp.SetEndpoints(loadTestExternalEndpoints(t))
	require.NoError(t, gcp.CreateProject(context.Background(), "proj-1", "folders/1"))
	require.NoError(t, gcp.SetIAMBindingETag(context.Background(), "proj-1", "group:devs@ex.com", "roles/viewer"))
	require.Equal(t, 2, iamAttempts)
}
