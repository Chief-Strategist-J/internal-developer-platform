/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD SOURCE TESTS (V.3, DO-BUILD-SOURCE)

 1. Role:
    - Verifies build_mode defaulting and validation (local ok, ci premium rule violation, unknown rejected) and dockerfile_path bounds.
 2. Invariants:
    - Pure rule assertions; zero inline comments below this header.
*/
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	k8sfake "k8s.io/client-go/kubernetes/fake"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	buildSourceDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	buildSourceEnv    = "staging"
	buildSourceImage  = "registry.local/app"
)

func buildSourceRequest(tenant, mode, dockerfile string) contracts.DeployRequest {
	return contracts.DeployRequest{
		TenantID: tenant, ServiceName: "demo-app", Environment: buildSourceEnv,
		ImageRepository: buildSourceImage, ImageDigest: buildSourceDigest,
		BuildMode: mode, DockerfilePath: dockerfile,
	}
}

func TestDOBuildSourceDefaultsToLocalDO_BUILD_MODE(t *testing.T) {
	for _, tenant := range []string{"tenant-a", "tenant-b"} {
		req, err := rules.NormalizeAndValidate(buildSourceRequest(tenant, "", "svc/Dockerfile"))
		if err != nil || req.BuildMode != contracts.BuildModeLocal || req.DockerfilePath != "svc/Dockerfile" {
			t.Fatalf("tenant %s: req = %+v err = %v", tenant, req, err)
		}
	}
}

func TestDOBuildSourceCIIsPremiumDO_BUILD_MODE_PREMIUM(t *testing.T) {
	_, err := rules.NormalizeAndValidate(buildSourceRequest("tenant-a", contracts.BuildModeCI, ""))
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.StatusCode != 422 || appErr.RuleID != contracts.RuleBuildModePremium {
		t.Fatalf("err = %v, want 422 %s", err, contracts.RuleBuildModePremium)
	}
}

func TestDOBuildSourceRejectsInvalidInputDO_BUILD_PATH_DO_REPOSITORY_URL_DO_COMMIT_META(t *testing.T) {
	cases := []contracts.DeployRequest{
		buildSourceRequest("tenant-a", "pipeline", ""),
		buildSourceRequest("tenant-a", "docker", ""),
		buildSourceRequest("tenant-b", contracts.BuildModeLocal, "../Dockerfile"),
		buildSourceRequest("tenant-b", contracts.BuildModeLocal, "/etc/Dockerfile"),
		buildSourceRequest("tenant-b", contracts.BuildModeLocal, strings.Repeat("a", contracts.MaxDockerfilePathLen+1)),
		withContextDir(buildSourceRequest("tenant-a", contracts.BuildModeLocal, ""), "../x"),
		withRepositoryURL(buildSourceRequest("tenant-a", contracts.BuildModeLocal, ""), "http://github.com/o/r"),
		withRepositoryURL(buildSourceRequest("tenant-a", contracts.BuildModeLocal, ""), "https://user:pw@github.com/o/r"),
		withCommitMessage(buildSourceRequest("tenant-a", contracts.BuildModeLocal, ""), "two\nlines"),
		withCommitMessage(buildSourceRequest("tenant-b", contracts.BuildModeLocal, ""), strings.Repeat("m", contracts.MaxCommitMessageLen+1)),
		withBuildDuration(buildSourceRequest("tenant-b", contracts.BuildModeLocal, ""), -1),
	}
	for _, c := range cases {
		_, err := rules.NormalizeAndValidate(c)
		appErr, ok := sharedErrors.AsApplicationError(err)
		if !ok || appErr.StatusCode != 400 {
			t.Errorf("mode %q path %q: err = %v, want 400", c.BuildMode, c.DockerfilePath, err)
		}
	}
}

const (
	buildSourceURL     = "https://github.com/acme/orders"
	buildSourceSegment = "docker..file/Dockerfile"
	buildSourceDurMs   = int64(4200)
)

func withContextDir(r contracts.DeployRequest, v string) contracts.DeployRequest {
	r.ContextDir = v
	return r
}

func withRepositoryURL(r contracts.DeployRequest, v string) contracts.DeployRequest {
	r.RepositoryURL = v
	return r
}

func withCommitMessage(r contracts.DeployRequest, v string) contracts.DeployRequest {
	r.CommitMessage = v
	return r
}

func withBuildDuration(r contracts.DeployRequest, v int64) contracts.DeployRequest {
	r.BuildDurationMs = v
	return r
}

func TestDOBuildSourceAcceptsDotsInsideSegmentsAndMetadataDOBuildSource(t *testing.T) {
	req := withRepositoryURL(buildSourceRequest("tenant-a", contracts.BuildModeLocal, buildSourceSegment), buildSourceURL)
	req = withBuildDuration(withCommitMessage(req, "fix: bug"), buildSourceDurMs)
	if _, err := rules.NormalizeAndValidate(req); err != nil {
		t.Fatalf("expected valid request, got %v", err)
	}
}

func TestDOBuildSourcePersistenceRoundTripDOBuildSource(t *testing.T) {
	env := newEnv(t)
	repo := env.repo
	tenantA, tenantB := env.tenant("a"), env.tenant("b")
	for n, tenant := range []string{tenantA, tenantB} {
		run := env.run(tenant, n+1, contracts.RunStatusPending, func(r *contracts.DeploymentRun) {
			r.DockerfilePath, r.ContextDir = "svc/Dockerfile", "svc"
			r.RepositoryID, r.RepositoryOwner, r.RepositoryName, r.RepositoryURL, r.Ref = "repo-1", "acme", "orders", buildSourceURL, "main"
			r.CommitSHA, r.CommitMessage, r.CommitAuthor, r.BuildDurationMs, r.TriggeredBy = "abc123", "fix: bug", "dev", buildSourceDurMs, "user-1"
		})
		if err := repo.SaveRun(context.Background(), run); err != nil {
			t.Fatal(err)
		}
		got, err := repo.GetRunByID(context.Background(), tenant, run.ID)
		if err != nil || got == nil || sourceFingerprint(*got) != sourceFingerprint(run) {
			t.Fatalf("tenant %s: round trip mismatch got=%+v err=%v", tenant, got, err)
		}
	}
	if other, _ := repo.GetRunByID(context.Background(), tenantB, env.runID(1)); other != nil {
		t.Fatal("run leaked across tenants")
	}
}

func sourceFingerprint(r contracts.DeploymentRun) string {
	parts := []string{r.BuildMode, r.DockerfilePath, r.ContextDir, r.RepositoryID, r.RepositoryOwner, r.RepositoryName, r.RepositoryURL, r.Ref, r.CommitSHA, r.CommitMessage, r.CommitAuthor, r.TriggeredBy}
	return strings.Join(parts, "|") + "|" + strconv.FormatInt(r.BuildDurationMs, 10)
}

func postDeployment(t *testing.T, payload map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		KubeClient:   k8sclient.NewKubernetesClient(k8sfake.NewSimpleClientset(), resilience.DefaultResilienceConfig()),
		SecurityGate: stubSecurityGate{admitted: true},
		PolicyGate:   stubPolicyGate{allowed: true},
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	middlewaretest.As(mux).ServeHTTP(rec, req)
	return rec
}

func buildSourcePayload(tenant string, extra map[string]any) map[string]any {
	p := map[string]any{
		"tenant_id": tenant, "service_name": "demo-orders-service", "environment": buildSourceEnv,
		"image_repository": buildSourceImage, "image_digest": buildSourceDigest,
	}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

func TestDOBuildSourceWireErrorsDO_BUILD_MODE_PREMIUM_AP_31(t *testing.T) {
	cases := []struct {
		name  string
		extra map[string]any
		want  int
	}{
		{"ci is premium", map[string]any{"build_mode": "ci"}, http.StatusUnprocessableEntity},
		{"unknown mode", map[string]any{"build_mode": "pipeline"}, http.StatusBadRequest},
		{"triggered_by is not accepted", map[string]any{"triggered_by": "mallory"}, http.StatusBadRequest},
		{"unknown field", map[string]any{"bogus": 1}, http.StatusBadRequest},
	}
	for _, c := range cases {
		rec := postDeployment(t, buildSourcePayload("acme-corp", c.extra))
		if rec.Code != c.want {
			t.Errorf("%s: expected %d, got %d %s", c.name, c.want, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "mallory") {
			t.Errorf("%s: rejected value echoed", c.name)
		}
	}
}

const (
	idempotencyKeyHeader = "Idempotency-Key"
	idempotencyTestKey   = "idem-build-source-1"
	idempotencyReusedRC  = http.StatusUnprocessableEntity
)

func TestDOBuildSourceRepositoryURLMustMatchOwnerAndNameDO_REPOSITORY_URL(t *testing.T) {
	good := withRepositoryURL(buildSourceRequest("tenant-a", contracts.BuildModeLocal, ""), buildSourceURL)
	good.RepositoryOwner, good.RepositoryName = "acme", "orders"
	if _, err := rules.NormalizeAndValidate(good); err != nil {
		t.Fatalf("matching url rejected: %v", err)
	}
	bad := good
	bad.RepositoryName = "other"
	_, err := rules.NormalizeAndValidate(bad)
	appErr, ok := sharedErrors.AsApplicationError(err)
	if !ok || appErr.StatusCode != http.StatusBadRequest || len(appErr.Fields) != 1 || appErr.Fields[0].Pointer != contracts.PointerRepoURL || appErr.Fields[0].Rule != contracts.RuleRepositoryURL {
		t.Fatalf("expected 400 with repository_url field error, got %+v", err)
	}
}

func TestDOBuildSourceIdempotencyBodyChangeIsReusedKeyIDEMPOTENCY_KEY_REUSED(t *testing.T) {
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Idempotency.Store = config.IdempotencyStoreMemory
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)
	tenant := "do-idem-" + hex8()
	mod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB:                    openDatabase(t),
		KubeClient:            k8sclient.NewKubernetesClient(k8sfake.NewSimpleClientset(), resilience.DefaultResilienceConfig()),
		SecurityGate:          stubSecurityGate{admitted: true},
		PolicyGate:            stubPolicyGate{allowed: true},
		IdempotencyMiddleware: middleware.NewIdempotencyMiddlewareWithStores(nil, apiCfg),
	})
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	send := func(extra map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(buildSourcePayload(tenant, extra))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/deployments", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(idempotencyKeyHeader, idempotencyTestKey+"-"+tenant)
		rec := httptest.NewRecorder()
		middlewaretest.As(mux).ServeHTTP(rec, req)
		return rec
	}
	first := send(map[string]any{"dockerfile_path": "a/Dockerfile"})
	if first.Code >= http.StatusInternalServerError {
		t.Fatalf("first request failed: %d %s", first.Code, first.Body.String())
	}
	for _, extra := range []map[string]any{
		{"dockerfile_path": "b/Dockerfile"},
		{"dockerfile_path": "a/Dockerfile", "build_mode": "ci"},
		{"dockerfile_path": "a/Dockerfile", "repository_url": buildSourceURL},
	} {
		if rec := send(extra); rec.Code != idempotencyReusedRC || !strings.Contains(rec.Body.String(), "IDEMPOTENCY_KEY_REUSED") {
			t.Errorf("body %v: expected 422 IDEMPOTENCY_KEY_REUSED, got %d %s", extra, rec.Code, rec.Body.String())
		}
	}
}
