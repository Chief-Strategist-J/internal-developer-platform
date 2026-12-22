/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS & COMPOSE POSTGRES TESTS (V.3 role 12)

 1. Role:
    - Exercises Applications, Environments, Overview/Activity/Config/Storage, Builds,
    ApplicationDeployments, Compose Projects, and Workloads against real PostgreSQL
    via BuildModule, REST Router/Handler, IdempotencyMiddleware, and middlewaretest.
 2. Invariants:
    - Every function <= 28 total lines; <= 5 parameters; zero comments below package line.
    - Zero Fake/Mock/Stub/InMemory types; zero cross-feature imports.
*/
package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
)

type appsReqSpec struct {
	tenant  string
	method  string
	path    string
	body    any
	ifMatch string
}

func newAppsComposeTestMux(t *testing.T) (*http.ServeMux, string) {
	t.Helper()
	db := openDatabase(t)
	cfg := &config.AppConfig{
		DeploymentOrchestrator: config.DeploymentOrchestratorConfig{
			MaxAppEnvironments:       50,
			MaxBuildArgs:             32,
			MaxBuildTags:             16,
			DefaultLogTail:           100,
			MaxLogTail:               1000,
			ComposeValidateMaxBytes:  65536,
			AsyncOperationPathPrefix: "/api/v1/operations/",
		},
	}
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:                    db,
		Config:                cfg,
		IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	return mux, "do-apps-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
}

func sendAppsReq(t *testing.T, mux http.Handler, spec appsReqSpec) *httptest.ResponseRecorder {
	t.Helper()
	var reader bytes.Reader
	if spec.body != nil {
		raw, err := json.Marshal(spec.body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = *bytes.NewReader(raw)
	}
	req := httptest.NewRequest(spec.method, spec.path, &reader)
	req.Header.Set(constants.HeaderXTenantID, spec.tenant)
	if spec.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if spec.method == http.MethodPost || spec.method == http.MethodPatch {
		req.Header.Set("Idempotency-Key", "idem-"+uuid.NewString())
	}
	if spec.ifMatch != "" {
		req.Header.Set(constants.HeaderIfMatch, spec.ifMatch)
	}
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

func decodeAppsEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder, wantCode int) T {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("want status %d, got %d: %s", wantCode, rec.Code, rec.Body.String())
	}
	var env struct {
		Success bool `json:"success"`
		Data    T    `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope: %v (%s)", err, rec.Body.String())
	}
	if !env.Success {
		t.Fatalf("expected success=true: %s", rec.Body.String())
	}
	return env.Data
}

func registerTestApp(t *testing.T, mux http.Handler, tenant, name string) contracts.Application {
	t.Helper()
	rec := sendAppsReq(t, mux, appsReqSpec{
		tenant: tenant,
		method: http.MethodPost,
		path:   constants.EndpointApps,
		body: contracts.RegisterApplicationRequest{
			Name:        name,
			DisplayName: "Orders API",
			OwnerTeam:   "payments",
			Source: &contracts.AppSource{
				RepositoryID:    "repo-orders",
				Branch:          "main",
				DockerfilePath:  "Dockerfile",
				ImageRepository: "ghcr.io/acme/orders",
			},
		},
	})
	return decodeAppsEnvelope[contracts.Application](t, rec, http.StatusCreated)
}

func TestAppsPostgres_CRUDEnvironmentsAndViews(t *testing.T) {
	mux, tenant := newAppsComposeTestMux(t)
	app := registerTestApp(t, mux, tenant, "orders-api-"+tenant[len(tenant)-6:])
	listRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: constants.EndpointApps + "?limit=10"})
	listed := decodeAppsEnvelope[contracts.ListPage[contracts.Application]](t, listRec, http.StatusOK)
	if len(listed.Items) != 1 || listed.Items[0].ID != app.ID {
		t.Fatalf("unexpected apps list: %+v", listed)
	}
	getRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + app.ID})
	got := decodeAppsEnvelope[contracts.Application](t, getRec, http.StatusOK)
	if got.Version != 1 || getRec.Header().Get("ETag") != `"1"` {
		t.Fatalf("unexpected app or etag: ver=%d etag=%q", got.Version, getRec.Header().Get("ETag"))
	}
	verifyAppPatchAndEnvs(t, mux, tenant, app)
	verifyAppTenantIsolationAndDelete(t, mux, tenant, app)
}

func verifyAppPatchAndEnvs(t *testing.T, mux http.Handler, tenant string, app contracts.Application) {
	t.Helper()
	noMatch := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPatch, path: "/api/v1/apps/" + app.ID, body: map[string]any{"displayName": "x"}})
	if noMatch.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 without If-Match, got %d", noMatch.Code)
	}
	patchedRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPatch, path: "/api/v1/apps/" + app.ID, body: map[string]any{"displayName": "Orders V2"}, ifMatch: `"1"`})
	patched := decodeAppsEnvelope[contracts.Application](t, patchedRec, http.StatusOK)
	if patched.Version != 2 || patched.DisplayName != "Orders V2" {
		t.Fatalf("unexpected patched app: %+v", patched)
	}
	k8sEnv := contracts.CreateAppEnvironmentRequest{Name: "staging", Target: contracts.DeploymentTarget{Type: "KUBERNETES", ClusterID: "cls-1", Namespace: "orders-stg"}}
	dkrEnv := contracts.CreateAppEnvironmentRequest{Name: "edge", Target: contracts.DeploymentTarget{Type: "DOCKER", HostID: "host_0123456789abcdef0123456789"}}
	decodeAppsEnvelope[contracts.AppEnvironment](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + app.ID + "/environments", body: k8sEnv}), http.StatusCreated)
	decodeAppsEnvelope[contracts.AppEnvironment](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + app.ID + "/environments", body: dkrEnv}), http.StatusCreated)
	verifyAppOverviewConfigStorage(t, mux, tenant, app.ID)
}

func verifyAppOverviewConfigStorage(t *testing.T, mux http.Handler, tenant, appID string) {
	t.Helper()
	envs := decodeAppsEnvelope[contracts.ListPage[contracts.AppEnvironment]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + appID + "/environments"}), http.StatusOK)
	if len(envs.Items) != 2 {
		t.Fatalf("expected 2 environments, got %d", len(envs.Items))
	}
	ov := decodeAppsEnvelope[contracts.ApplicationOverview](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + appID + "/overview"}), http.StatusOK)
	if len(ov.Environments) != 2 {
		t.Fatalf("expected 2 env summaries in overview, got %d", len(ov.Environments))
	}
	cfg := decodeAppsEnvelope[contracts.ApplicationConfigurationSummary](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + appID + "/configuration"}), http.StatusOK)
	if cfg.AppID != appID || len(cfg.Environments) != 2 {
		t.Fatalf("unexpected configuration: %+v", cfg)
	}
	st := decodeAppsEnvelope[contracts.ApplicationStorage](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + appID + "/storage"}), http.StatusOK)
	if st.AppID != appID {
		t.Fatalf("unexpected storage appId: %+v", st)
	}
}

func verifyAppTenantIsolationAndDelete(t *testing.T, mux http.Handler, tenant string, app contracts.Application) {
	t.Helper()
	otherRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant + "-other", method: http.MethodGet, path: "/api/v1/apps/" + app.ID})
	if otherRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for foreign tenant, got %d", otherRec.Code)
	}
	delRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodDelete, path: "/api/v1/apps/" + app.ID + "?confirmName=" + app.Name, ifMatch: `"2"`})
	op := decodeAppsEnvelope[contracts.AsyncOperation](t, delRec, http.StatusAccepted)
	if op.Kind != "APP_DELETE" || op.Resource.ID != app.ID {
		t.Fatalf("unexpected delete operation: %+v", op)
	}
}

func TestBuildsAndAppDeploymentsPostgres(t *testing.T) {
	mux, tenant := newAppsComposeTestMux(t)
	app := registerTestApp(t, mux, tenant, "billing-api-"+tenant[len(tenant)-6:])
	buildReq := contracts.TriggerBuildRequest{RepositoryID: "repo-billing", Ref: "refs/heads/main", Tags: []string{"v1"}}
	bld := decodeAppsEnvelope[contracts.Build](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + app.ID + "/builds", body: buildReq}), http.StatusAccepted)
	bList := decodeAppsEnvelope[contracts.ListPage[contracts.Build]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + app.ID + "/builds"}), http.StatusOK)
	if len(bList.Items) != 1 || bList.Items[0].ID != bld.ID {
		t.Fatalf("unexpected builds list: %+v", bList)
	}
	verifyBuildSubroutes(t, mux, tenant, bld.ID)
	verifyAppDeploymentLifecycle(t, mux, tenant, app.ID, bld.ID)
}

func verifyBuildSubroutes(t *testing.T, mux http.Handler, tenant, buildID string) {
	t.Helper()
	got := decodeAppsEnvelope[contracts.Build](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/builds/" + buildID}), http.StatusOK)
	if got.ID != buildID {
		t.Fatalf("unexpected build id: %s", got.ID)
	}
	decodeAppsEnvelope[contracts.ListPage[contracts.LogLine]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/builds/" + buildID + "/logs"}), http.StatusOK)
	decodeAppsEnvelope[contracts.ListPage[contracts.BuildArtifact]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/builds/" + buildID + "/artifacts"}), http.StatusOK)
	cancelOp := decodeAppsEnvelope[contracts.AsyncOperation](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/builds/" + buildID + "/cancel"}), http.StatusAccepted)
	if cancelOp.Kind != "BUILD_CANCEL" {
		t.Fatalf("unexpected cancel op: %+v", cancelOp)
	}
	retry := decodeAppsEnvelope[contracts.Build](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/builds/" + buildID + "/retry"}), http.StatusAccepted)
	if retry.RetryOfBuildID != buildID {
		t.Fatalf("expected retryOfBuildId=%s, got %s", buildID, retry.RetryOfBuildID)
	}
}

func verifyAppDeploymentLifecycle(t *testing.T, mux http.Handler, tenant, appID, buildID string) {
	t.Helper()
	k8sEnv := contracts.CreateAppEnvironmentRequest{Name: "prod", Target: contracts.DeploymentTarget{Type: "KUBERNETES", ClusterID: "cls-1", Namespace: "billing"}}
	dkrEnv := contracts.CreateAppEnvironmentRequest{Name: "docker-dev", Target: contracts.DeploymentTarget{Type: "DOCKER", HostID: "host_0123456789abcdef0123456789"}}
	sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + appID + "/environments", body: k8sEnv})
	sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + appID + "/environments", body: dkrEnv})
	badReq := contracts.CreateDeploymentRequest{Environment: "docker-dev", Image: contracts.ImageRef{Repository: "ghcr.io/acme/b", Tag: "v1"}, Runtime: contracts.RuntimeSpec{Replicas: 1}, Strategy: contracts.DeploymentStrategy{Type: "CANARY"}}
	badRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + appID + "/deployments", body: badReq})
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for CANARY on DOCKER target, got %d: %s", badRec.Code, badRec.Body.String())
	}
	okReq := contracts.CreateDeploymentRequest{Environment: "prod", Image: contracts.ImageRef{Repository: "ghcr.io/acme/b", Tag: "v1"}, Runtime: contracts.RuntimeSpec{Replicas: 2}, Strategy: contracts.DeploymentStrategy{Type: "ROLLING"}, BuildID: buildID}
	op := decodeAppsEnvelope[contracts.AsyncOperation](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/apps/" + appID + "/deployments", body: okReq}), http.StatusAccepted)
	verifyDeploymentSubroutes(t, mux, tenant, appID, op.Resource.ID)
}

func verifyDeploymentSubroutes(t *testing.T, mux http.Handler, tenant, appID, depID string) {
	t.Helper()
	list := decodeAppsEnvelope[contracts.ListPage[contracts.ApplicationDeployment]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + appID + "/deployments"}), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].ID != depID {
		t.Fatalf("unexpected app deployments: %+v", list)
	}
	act := decodeAppsEnvelope[contracts.ListPage[contracts.ApplicationActivityEntry]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/apps/" + appID + "/activity"}), http.StatusOK)
	if len(act.Items) == 0 {
		t.Fatalf("expected deployment activity entry")
	}
	st := decodeAppsEnvelope[contracts.DeploymentStatusView](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/deployments/" + depID + "/status"}), http.StatusOK)
	if st.DeploymentID != depID {
		t.Fatalf("unexpected status view: %+v", st)
	}
	verifyDeploymentLogsEventsDiffCancel(t, mux, tenant, depID)
}

func verifyDeploymentLogsEventsDiffCancel(t *testing.T, mux http.Handler, tenant, depID string) {
	t.Helper()
	decodeAppsEnvelope[contracts.ListPage[contracts.LogLine]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/deployments/" + depID + "/logs"}), http.StatusOK)
	decodeAppsEnvelope[contracts.ListPage[contracts.DeploymentEvent]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/deployments/" + depID + "/events"}), http.StatusOK)
	diff := decodeAppsEnvelope[contracts.DeploymentDiff](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/deployments/" + depID + "/diff"}), http.StatusOK)
	if diff.ToDeploymentID != depID {
		t.Fatalf("unexpected diff: %+v", diff)
	}
	cancel := decodeAppsEnvelope[contracts.AsyncOperation](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/deployments/" + depID + "/cancel"}), http.StatusAccepted)
	if cancel.Kind != "DEPLOYMENT_CANCEL" {
		t.Fatalf("unexpected cancel op: %+v", cancel)
	}
	wkRec := sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: constants.EndpointDeploymentWorkloads})
	if wkRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when k8s and docker runtime are unconfigured, got %d: %s", wkRec.Code, wkRec.Body.String())
	}
}

func TestComposeProjectsPostgresAndRedaction(t *testing.T) {
	mux, tenant := newAppsComposeTestMux(t)
	yamlBody := "services:\n  web:\n    image: nginx:1.27\n    environment:\n      DB_PASSWORD: supersecret\n      API_TOKEN: tok-123\n      APP_ENV: prod\n"
	req := contracts.CreateComposeProjectRequest{
		Name:   "stack-" + tenant[len(tenant)-6:],
		HostID: "host_0123456789abcdef0123456789",
		File:   contracts.ComposeFileSource{Type: "INLINE", Content: yamlBody},
	}
	proj := decodeAppsEnvelope[contracts.ComposeProject](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: constants.EndpointComposeProjects, body: req}), http.StatusCreated)
	list := decodeAppsEnvelope[contracts.ListPage[contracts.ComposeProject]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: constants.EndpointComposeProjects}), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].ID != proj.ID {
		t.Fatalf("unexpected compose projects: %+v", list)
	}
	verifyComposeLifecycleAndConfig(t, mux, tenant, proj.ID)
}

func verifyComposeLifecycleAndConfig(t *testing.T, mux http.Handler, tenant, projectID string) {
	t.Helper()
	got := decodeAppsEnvelope[contracts.ComposeProject](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/compose/projects/" + projectID}), http.StatusOK)
	if got.ID != projectID {
		t.Fatalf("unexpected compose project: %+v", got)
	}
	val := decodeAppsEnvelope[contracts.ComposeValidationResult](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/compose/projects/" + projectID + "/validate"}), http.StatusOK)
	if !val.Valid {
		t.Fatalf("expected valid compose yaml: %+v", val)
	}
	for _, action := range []string{"deploy", "up", "restart", "down"} {
		op := decodeAppsEnvelope[contracts.AsyncOperation](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodPost, path: "/api/v1/compose/projects/" + projectID + "/" + action}), http.StatusAccepted)
		if op.Resource.ID != projectID {
			t.Fatalf("action %s returned wrong resource %+v", action, op)
		}
	}
	verifyComposeServicesLogsAndConfig(t, mux, tenant, projectID)
}

func verifyComposeServicesLogsAndConfig(t *testing.T, mux http.Handler, tenant, projectID string) {
	t.Helper()
	svcs := decodeAppsEnvelope[contracts.ListPage[contracts.ComposeService]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/compose/projects/" + projectID + "/services"}), http.StatusOK)
	if len(svcs.Items) != 1 || svcs.Items[0].Name != "web" {
		t.Fatalf("unexpected compose services: %+v", svcs)
	}
	decodeAppsEnvelope[contracts.ListPage[contracts.LogLine]](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/compose/projects/" + projectID + "/logs"}), http.StatusOK)
	cfg := decodeAppsEnvelope[contracts.ComposeConfig](t, sendAppsReq(t, mux, appsReqSpec{tenant: tenant, method: http.MethodGet, path: "/api/v1/compose/projects/" + projectID + "/config"}), http.StatusOK)
	if strings.Contains(cfg.Content, "supersecret") || strings.Contains(cfg.Content, "tok-123") || len(cfg.RedactedKeys) != 2 {
		t.Fatalf("expected redacted compose config, got keys=%v content=%q", cfg.RedactedKeys, cfg.Content)
	}
}
