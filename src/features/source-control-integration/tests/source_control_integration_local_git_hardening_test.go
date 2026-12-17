/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL LOCAL GIT, 9-EVENT WEBHOOK & DLQ HARDENING TESTS (5.G, I-53, H-78)

 1. Role:
    - Verifies all 10 /local/* REST endpoints, RBAC ActionRead vs ActionExecute, Idempotency-Key enforcement, LocalGitWorkerLifecycle with real go-git/v5 + secret-scrubbed execution_logs, stale RUNNING job recovery, all 9 GitHub webhook events, I-53 stale push rejection, 5-attempt DLQ + replay, cross-tenant/user/workspace isolation, and failed-action audit trail completeness.
 2. Invariants:
    - Uses the Postgres adapter + local bare git repo + loopback httptest servers; zero external network calls or mid-function comments below this header.
*/
package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/source-control-integration/internal/service"
	githubclient "internal-developer-platform/src/infra/clients/github"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type subjectSwitchAuthz struct {
	mu        sync.Mutex
	tenantID  string
	userID    string
	allowExec bool
	allowWr   bool
}

func (a *subjectSwitchAuthz) set(tenantID, userID string, allowExec, allowWr bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tenantID, a.userID, a.allowExec, a.allowWr = tenantID, userID, allowExec, allowWr
}

func (a *subjectSwitchAuthz) Check(_ context.Context, _ authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	return authz.DecisionPermit, nil
}

func (a *subjectSwitchAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, tok string, route authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if tok == "" {
		return nil, kernel.NewPortError(kernel.PortErrorCredential, "missing token", nil)
	}
	a.mu.Lock()
	t, u, ex, wr := a.tenantID, a.userID, a.allowExec, a.allowWr
	a.mu.Unlock()
	if route.Action == authz.ActionExecute && !ex {
		return nil, sharedErrors.NewForbiddenError("execute denied")
	}
	if route.Action == authz.ActionWrite && !wr {
		return nil, sharedErrors.NewForbiddenError("write denied")
	}
	return &authz.SubjectContext{ID: u, TenantID: t, Roles: []string{"developer"}}, nil
}

func (a *subjectSwitchAuthz) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }
func (a *subjectSwitchAuthz) VerifyDelegationScope(context.Context, bool, string, string) error {
	return nil
}

type localGitHarness struct {
	mux        *http.ServeMux
	repo       *adapters.PostgresAdapter
	pool       *sql.DB
	tenant     string
	install    string
	svc        *service.SourceControlService
	cfg        contracts.Config
	secrets    *memSecretStore
	notifier   *recordingNotifier
	authz      *subjectSwitchAuthz
	connID     string
	repoID     string
	bareDir    string
	headBranch string
	headSHA    string
	serverURL  string
	now        time.Time
}

func findLocalGitHTTPBackend(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Skipf("git unavailable: %v", err)
	}
	p := filepath.Join(strings.TrimSpace(string(out)), "git-http-backend")
	if _, statErr := os.Stat(p); statErr != nil {
		t.Skipf("git-http-backend unavailable: %v", statErr)
	}
	return p
}

func initLocalBareRepo(t *testing.T) (string, string, string) {
	t.Helper()
	projectRoot := t.TempDir()
	bareDir := filepath.Join(projectRoot, "acme", "svc.git")
	bare, err := git.PlainInit(bareDir, true)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := bare.Config()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Raw.Section("http").SetOption("receivepack", "true")
	if err := bare.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := bare.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	seedDir := filepath.Join(t.TempDir(), "seed")
	seedRepo, err := git.PlainInit(seedDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := seedRepo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, plumbing.NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	wt, err := seedRepo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seedDir, "README.md"), []byte("hello\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	h, err := wt.Commit("initial", &git.CommitOptions{Author: &object.Signature{Name: "alice", Email: "alice@example.com", When: time.Now().UTC()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seedRepo.CreateRemote(&gitconfig.RemoteConfig{Name: "origin", URLs: []string{bareDir}}); err != nil {
		t.Fatal(err)
	}
	if err := seedRepo.Push(&git.PushOptions{RemoteName: "origin", RefSpecs: []gitconfig.RefSpec{"refs/heads/main:refs/heads/main"}}); err != nil {
		t.Fatal(err)
	}
	return projectRoot, bareDir, h.String()
}

func newLocalGitHarness(t *testing.T, authSHA string) *localGitHarness {
	t.Helper()
	pool := sciOpenReady(t)
	tenant := sciUniqueTenant(t, "tenant-a")
	install := strconv.FormatInt(time.Now().UnixMicro(), 10)
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)

	projectRoot, bareDir, seedSHA := initLocalBareRepo(t)
	if authSHA == "" {
		authSHA = seedSHA
	}
	gitCGI := &cgi.Handler{
		Path: findLocalGitHTTPBackend(t),
		Env:  []string{"GIT_PROJECT_ROOT=" + projectRoot, "GIT_HTTP_EXPORT_ALL=1"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/acme/svc.git") {
			gitCGI.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user":
			w.Header().Set("X-OAuth-Scopes", "repo, workflow, admin:repo_hook")
			_, _ = w.Write([]byte(`{"id":1,"login":"bot"}`))
		case "/orgs/acme/repos":
			_, _ = w.Write([]byte(`[{"id":10,"name":"svc","full_name":"acme/svc","default_branch":"main","owner":{"login":"acme"},"permissions":{"pull":true,"push":true,"admin":true}}]`))
		case "/repos/acme/svc":
			_, _ = w.Write([]byte(`{"id":10,"name":"svc","full_name":"acme/svc","default_branch":"main","owner":{"login":"acme"},"permissions":{"pull":true,"push":true,"admin":true}}`))
		case "/repos/acme/svc/branches/main":
			_, _ = fmt.Fprintf(w, `{"name":"main","commit":{"sha":%q},"protected":true}`, authSHA)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	now := time.Unix(1700000000, 0).UTC()
	cfg, _ := testHostConfig(t, srv.URL, tenant)
	cfg.LocalWorkspaceRoot = t.TempDir()
	cfg.LocalJobTimeoutSeconds = 30
	cfg.WebhookRatePerMinute = 1000
	ghSpec := cfg.Providers["github"]
	ghSpec.WebhookScheme = contracts.SchemeHMACPrefixed
	ghSpec.WebhookSignatureHeader = "X-Hub-Signature-256"
	ghSpec.WebhookDeliveryHeader = "X-GitHub-Delivery"
	ghSpec.WebhookEventHeader = "X-GitHub-Event"
	cfg.Providers["github"] = ghSpec
	secrets := newMemSecretStore()
	_, _ = secrets.Store(context.Background(), tenant, "gh-tok", contracts.NewCredential("ghp_secretLocalToken123456"))
	whRef, _ := secrets.Store(context.Background(), tenant, "wh-sec", contracts.NewCredential("wh-secret-val"))
	ghClient := githubclient.NewClient(githubclient.Config{AllowInsecureLoopback: true, Timeout: 5 * time.Second})
	repo := adapters.NewPostgresAdapter(pool)
	notifier := &recordingNotifier{tenant: tenant}
	svc := service.NewSourceControlService(service.Deps{
		Repo: newSciScopedRepo(pool, tenant), Providers: adapters.NewRegistryAdapter(cfg, adapters.NewGitHubAdapter(cfg, ghClient)),
		GitExec: adapters.NewGitExecAdapter(cfg), Secrets: secrets, Notifier: notifier,
		Guard:   adapters.NewNetworkGuard(nil, true),
		Runtime: contracts.Runtime{IDs: contracts.DefaultRuntime().IDs, Clock: fixedClock{now: now}}, Config: cfg,
	})
	sw := &subjectSwitchAuthz{tenantID: tenant, userID: "user-1", allowExec: true, allowWr: true}
	rbacMW := middleware.NewRBACMiddleware(sw)
	idempMW := middlewaretest.NewIdempotencyMiddlewareWithConfig(apiCfg)
	mux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, cfg), rbacMW, idempMW).RegisterRoutes(mux)

	reg := doAuthJSON(mux, http.MethodPost, constants.EndpointSourceControlConnections, "k-lg-conn", "", map[string]any{
		"provider": "github", "name": "corp", "baseUrl": srv.URL, "authScheme": "token",
		"credentialRefs": map[string]string{"token": "sec_gh-tok"},
	})
	if reg.Code != http.StatusCreated {
		t.Fatalf("register connection failed: %d %s", reg.Code, reg.Body.String())
	}
	var regEnv struct {
		Data struct {
			ConnectionID string `json:"connectionId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &regEnv)
	connID := regEnv.Data.ConnectionID

	syncRec := doAuthJSON(mux, http.MethodPost, "/api/v1/source-control/connections/"+connID+"/repositories:sync", "k-lg-sync", "", map[string]any{
		"org": "acme", "purposes": []string{contracts.PurposeRead, contracts.PurposeWriteBranch},
	})
	if syncRec.Code != http.StatusOK {
		t.Fatalf("sync repos failed: %d %s", syncRec.Code, syncRec.Body.String())
	}
	var syncEnv struct {
		Data []struct {
			RepositoryID string `json:"repositoryId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(syncRec.Body.Bytes(), &syncEnv)
	repoID := syncEnv.Data[0].RepositoryID
	extID, _ := sciNewPrefixed(t, contracts.IDPrefixConnection)
	if err := repo.RunTenant(context.Background(), tenant, func(ctx context.Context) error {
		r, gErr := repo.GetRepository(ctx, tenant, repoID)
		if gErr != nil {
			return gErr
		}
		r.WebhookSecretRef, r.Version = whRef, r.Version+1
		if err := repo.UpdateRepository(ctx, r); err != nil {
			return err
		}
		return repo.PutExternalID(ctx, contracts.ExternalID{
			ID: extID, TenantID: tenant, OwnerKind: contracts.OwnerConnection,
			OwnerID: connID, System: "github", Kind: contracts.ExternalInstall, ExternalID: install, CreatedAt: now,
		})
	}); err != nil {
		t.Fatalf("seed webhook install mapping: %v", err)
	}
	return &localGitHarness{
		mux: mux, repo: repo, pool: pool, tenant: tenant, install: install, svc: svc, cfg: cfg, secrets: secrets, notifier: notifier, authz: sw,
		connID: connID, repoID: repoID, bareDir: bareDir, headBranch: "main", headSHA: authSHA, serverURL: srv.URL, now: now,
	}
}

func decodeJobID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Data contracts.LocalGitJobView `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode job envelope: %v body=%s", err, rec.Body.String())
	}
	return env.Data.JobID
}

func TestLocalGit_EndpointsRBACIdempotencyAndWorkerExecution(t *testing.T) {
	h := newLocalGitHarness(t, "")
	base := "/api/v1/source-control/repositories/" + h.repoID + "/local"

	if rec := doAuthJSON(h.mux, http.MethodPost, base+"/clone", "", "", map[string]any{"branch": "main"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on missing Idempotency-Key, got %d", rec.Code)
	}
	h.authz.set(h.tenant, "viewer-1", false, false)
	for _, op := range []string{"clone", "fetch", "checkout", "pull", "commit", "push", "compare"} {
		if rec := doAuthJSON(h.mux, http.MethodPost, base+"/"+op, "k-rbac-"+op, "", map[string]any{"branch": "feat/x"}); rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for Viewer on %s, got %d", op, rec.Code)
		}
	}
	if rec := doAuthJSON(h.mux, http.MethodGet, base+"/jobs", "", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for Viewer ActionRead on /local/jobs, got %d", rec.Code)
	}
	h.authz.set(h.tenant, "user-1", true, true)

	if rec := doAuthJSON(h.mux, http.MethodPost, base+"/commit", "k-prot-commit", "", map[string]any{
		"branch": "main", "message": "blocked", "files": []map[string]string{{"path": "a.txt", "content": "x"}},
	}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 SCI_PROTECTED_BRANCH on main commit, got %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doAuthJSON(h.mux, http.MethodPost, base+"/commit", "k-unsafe-path", "", map[string]any{
		"branch": "feat/ok", "message": "bad", "files": []map[string]string{{"path": "../escape.txt", "content": "x"}},
	}); rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 400/422 on unsafe path, got %d body=%s", rec.Code, rec.Body.String())
	}

	clone1 := doAuthJSON(h.mux, http.MethodPost, base+"/clone", "k-clone-1", "", map[string]any{"branch": "main"})
	if clone1.Code != http.StatusAccepted {
		t.Fatalf("expected 202 clone, got %d body=%s", clone1.Code, clone1.Body.String())
	}
	cloneJobID := decodeJobID(t, clone1)
	cloneReplay := doAuthJSON(h.mux, http.MethodPost, base+"/clone", "k-clone-1", "", map[string]any{"branch": "main"})
	if cloneReplay.Code != http.StatusAccepted || decodeJobID(t, cloneReplay) != cloneJobID {
		t.Fatalf("expected idempotent replay returning same jobId %s, got %d %s", cloneJobID, cloneReplay.Code, cloneReplay.Body.String())
	}
	if mismatch := doAuthJSON(h.mux, http.MethodPost, base+"/clone", "k-clone-1", "", map[string]any{"branch": "other"}); mismatch.Code != http.StatusBadRequest && mismatch.Code != http.StatusConflict && mismatch.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected idempotency mismatch rejection, got %d %s", mismatch.Code, mismatch.Body.String())
	}

	lc := lifecycle.NewLocalGitWorkerLifecycle(h.svc, h.cfg)
	if lc.Name() == "" {
		t.Fatal("expected worker lifecycle name")
	}
	if n, err := h.svc.ProcessQueuedJobs(context.Background(), 10); err != nil || n != 1 {
		t.Fatalf("ProcessQueuedJobs clone failed: n=%d err=%v", n, err)
	}
	stRec := doAuthJSON(h.mux, http.MethodGet, base+"/status", "", "", nil)
	if stRec.Code != http.StatusOK || !strings.Contains(stRec.Body.String(), `"branch":"main"`) {
		t.Fatalf("expected 200 status on main after clone, got %d %s", stRec.Code, stRec.Body.String())
	}

	for _, step := range []struct {
		op   string
		key  string
		body map[string]any
	}{
		{"checkout", "k-co-1", map[string]any{"branch": "feat/lg", "createBranch": true}},
		{"commit", "k-cm-1", map[string]any{"branch": "feat/lg", "message": "add service file", "files": []map[string]string{{"path": "svc.txt", "content": "ok\n"}}}},
		{"push", "k-ps-1", map[string]any{"branch": "feat/lg"}},
		{"compare", "k-cp-1", map[string]any{"baseBranch": "main", "headBranch": "feat/lg"}},
		{"fetch", "k-ft-1", map[string]any{}},
		{"pull", "k-pl-1", map[string]any{"branch": "feat/lg"}},
	} {
		rec := doAuthJSON(h.mux, http.MethodPost, base+"/"+step.op, step.key, "", step.body)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s enqueue failed: %d %s", step.op, rec.Code, rec.Body.String())
		}
		jobID := decodeJobID(t, rec)
		if n, err := h.svc.ProcessQueuedJobs(context.Background(), 10); err != nil || n != 1 {
			t.Fatalf("%s worker execution failed: n=%d err=%v", step.op, n, err)
		}
		det := doAuthJSON(h.mux, http.MethodGet, "/api/v1/source-control/local/jobs/"+jobID, "", "", nil)
		if det.Code != http.StatusOK || !strings.Contains(det.Body.String(), `"status":"SUCCEEDED"`) {
			t.Fatalf("%s job detail expected SUCCEEDED, got %d %s", step.op, det.Code, det.Body.String())
		}
		if strings.Contains(det.Body.String(), "ghp_secretLocalToken123456") {
			t.Fatalf("token leaked in execution_logs for %s: %s", step.op, det.Body.String())
		}
	}

	jobsList := doAuthJSON(h.mux, http.MethodGet, base+"/jobs?status=SUCCEEDED&limit=10", "", "", nil)
	if jobsList.Code != http.StatusOK || !strings.Contains(jobsList.Body.String(), cloneJobID) {
		t.Fatalf("expected SUCCEEDED jobs list to include %s, got %d %s", cloneJobID, jobsList.Code, jobsList.Body.String())
	}

	h.cfg.KillSwitch = true
	ksSvc := service.NewSourceControlService(service.Deps{
		Repo: h.repo, Providers: adapters.NewRegistryAdapter(h.cfg, nil), Secrets: h.secrets,
		Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: h.cfg,
	})
	ksMux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(ksSvc, h.cfg), middleware.NewRBACMiddleware(h.authz), nil).RegisterRoutes(ksMux)
	if rec := doAuthJSON(ksMux, http.MethodPost, base+"/fetch", "k-503", "", map[string]any{}); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when idempotency middleware absent, got %d", rec.Code)
	}
	if _, err := ksSvc.LocalGitStatus(context.Background(), contracts.LocalGitStatusQuery{TenantID: h.tenant, Actor: "user-1", RepositoryID: h.repoID}); !errors.Is(err, contracts.ErrProviderUnavailable) {
		t.Fatalf("expected ErrProviderUnavailable when GitExec nil, got %v", err)
	}
	if err := h.repo.RunTenant(context.Background(), h.tenant, func(ctx context.Context) error {
		logID, logPub := sciNewPrefixed(t, contracts.IDPrefixLog)
		_, jobPub := sciNewPrefixed(t, contracts.IDPrefixJob)
		return h.repo.AppendLog(ctx, contracts.ExecutionLog{ID: logID, PublicID: logPub, TenantID: h.tenant, JobID: jobPub, Seq: 0, Stream: contracts.StreamStdout, Chunk: "x", CreatedAt: h.now})
	}); !errors.Is(err, contracts.ErrNotFound) {
		t.Fatalf("expected PostgresAdapter.AppendLog to return ErrNotFound for missing parent job, got %v", err)
	}
	oversize := contracts.LocalGitCommand{
		TenantID: h.tenant, Actor: "user-1", RepositoryID: h.repoID, Operation: contracts.LocalOpCommit,
		Branch: "feat/lg", Message: "big", IdempotencyKey: "k-big",
		Files: []contracts.LocalGitFileWrite{{Path: "a.txt", Content: strings.Repeat("Z", 1<<20+1)}},
	}
	if err := oversize.Normalize(); err == nil {
		t.Fatal("expected LocalGitCommand.Normalize to reject oversize file content")
	}
}

func TestWebhooks_All9EventsStalePushDLQReplayAndIsolation(t *testing.T) {
	authHead := "9999999999999999999999999999999999999999"
	h := newLocalGitHarness(t, authHead)

	var runID string
	bindingID, bindingPub := sciNewPrefixed(t, contracts.IDPrefixBinding)
	runInternalID, runPub := sciNewPrefixed(t, contracts.IDPrefixRun)
	extRunID, _ := sciNewPrefixed(t, contracts.IDPrefixRun)
	if err := h.repo.RunTenant(context.Background(), h.tenant, func(ctx context.Context) error {
		b := contracts.CIBinding{ID: bindingID, PublicID: bindingPub, TenantID: h.tenant, RepositoryID: h.repoID, CISystem: "github-actions", PipelineRef: "ci.yml", Version: 1, CreatedAt: h.now}
		if err := h.repo.InsertBinding(ctx, b); err != nil {
			return err
		}
		r := contracts.CIRun{ID: runInternalID, PublicID: runPub, TenantID: h.tenant, BindingID: bindingPub, RepositoryID: h.repoID, Ref: "main", CommitSHA: authHead, IdempotencyKey: "k-run-1", ProviderRunID: "555", State: contracts.RunQueued, Version: 1, CreatedAt: h.now, UpdatedAt: h.now}
		if err := h.repo.InsertRun(ctx, r); err != nil {
			return err
		}
		runID = r.PublicID
		return h.repo.PutExternalID(ctx, contracts.ExternalID{ID: extRunID, TenantID: h.tenant, OwnerKind: contracts.OwnerRun, OwnerID: r.PublicID, System: "github", Kind: contracts.ExternalRun, ExternalID: h.repoID + "/555", CreatedAt: h.now})
	}); err != nil {
		t.Fatalf("seed ci binding/run: %v", err)
	}

	events := []struct {
		event string
		deliv string
		body  string
	}{
		{"push", "ev-push-fresh", fmt.Sprintf(`{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"ref":"refs/heads/main","after":%q}`, authHead)},
		{"create", "ev-create", `{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"ref":"feat/new","ref_type":"branch"}`},
		{"delete", "ev-delete", `{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"ref":"feat/old","ref_type":"branch","deleted":true}`},
		{"workflow_run", "ev-wfrun", fmt.Sprintf(`{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"workflow_run":{"id":555,"status":"completed","conclusion":"success","head_branch":"main","head_sha":%q}}`, authHead)},
		{"workflow_job", "ev-wfjob", `{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"workflow_job":{"id":888,"run_id":555,"status":"in_progress"}}`},
		{"pull_request", "ev-pr", `{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"action":"opened","number":14,"pull_request":{"number":14,"state":"open","merged":false,"head":{"ref":"feat/pr","sha":"1111111111111111111111111111111111111111"}}}`},
		{"check_suite", "ev-cs", `{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"check_suite":{"id":999,"status":"completed","conclusion":"success","head_branch":"main","head_sha":"2222222222222222222222222222222222222222"}}`},
		{"installation_repositories", "ev-inst-repos", `{"installation":{"id":777},"action":"removed","repositories_removed":[{"full_name":"acme/svc"}]}`},
		{"installation", "ev-inst", `{"installation":{"id":777},"action":"suspend"}`},
	}

	ts := strconv.FormatInt(h.now.Unix(), 10)
	for _, ev := range events {
		ev.body = strings.ReplaceAll(ev.body, "777", h.install)
		req := httptest.NewRequest(http.MethodPost, constants.EndpointSourceControlGitHubWebhook, strings.NewReader(ev.body))
		req.RemoteAddr = "198.51.100.10:12345"
		req.Header.Set("X-GitHub-Delivery", ev.deliv)
		req.Header.Set("X-GitHub-Event", ev.event)
		req.Header.Set("X-GitHub-Hook-Installation-Target-Id", h.install)
		req.Header.Set("X-GitHub-Hook-Timestamp", ts)
		req.Header.Set("X-Hub-Signature-256", signGitHubPayload("wh-secret-val", []byte(ev.body)))
		rec := httptest.NewRecorder()
		h.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("event %s expected 202, got %d body=%s", ev.event, rec.Code, rec.Body.String())
		}
	}

	processed, err := h.svc.ProcessInbox(context.Background(), 20)
	if err != nil || processed != 9 {
		t.Fatalf("expected 9 webhook events processed, got processed=%d err=%v", processed, err)
	}
	if err := h.repo.RunTenant(context.Background(), h.tenant, func(ctx context.Context) error {
		run, rErr := h.repo.GetRun(ctx, h.tenant, runID)
		if rErr != nil || run.State != contracts.RunSucceeded {
			t.Fatalf("expected linked ci_run SUCCEEDED, got %+v err=%v", run, rErr)
		}
		conn, cErr := h.repo.GetConnection(ctx, h.tenant, h.connID)
		if cErr != nil || conn.State != contracts.ConnectionSuspended {
			t.Fatalf("expected installation suspend to transition connection SUSPENDED, got %+v err=%v", conn, cErr)
		}
		repoRec, rpErr := h.repo.GetRepository(ctx, h.tenant, h.repoID)
		if rpErr != nil || repoRec.State != contracts.RepositoryDegraded {
			t.Fatalf("expected installation_repositories removed to mark repository DEGRADED, got %+v err=%v", repoRec, rpErr)
		}
		conn.State, conn.Version = contracts.ConnectionActive, conn.Version+1
		if uErr := h.repo.UpdateConnection(ctx, conn); uErr != nil {
			return uErr
		}
		repoRec.State, repoRec.Version = contracts.RepositoryActive, repoRec.Version+1
		return h.repo.UpdateRepository(ctx, repoRec)
	}); err != nil {
		t.Fatalf("verify webhook effects and restore state: %v", err)
	}

	h.notifier.events = nil
	staleBody := strings.ReplaceAll(`{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"ref":"refs/heads/main","after":"0000000000000000000000000000000000000000"}`, "777", h.install)
	staleReq := httptest.NewRequest(http.MethodPost, constants.EndpointSourceControlGitHubWebhook, strings.NewReader(staleBody))
	staleReq.RemoteAddr = "198.51.100.11:12345"
	staleReq.Header.Set("X-GitHub-Delivery", "ev-stale-push")
	staleReq.Header.Set("X-GitHub-Event", "push")
	staleReq.Header.Set("X-GitHub-Hook-Installation-Target-Id", h.install)
	staleReq.Header.Set("X-GitHub-Hook-Timestamp", ts)
	staleReq.Header.Set("X-Hub-Signature-256", signGitHubPayload("wh-secret-val", []byte(staleBody)))
	staleRec := httptest.NewRecorder()
	h.mux.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusAccepted {
		t.Fatalf("stale push expected 202, got %d", staleRec.Code)
	}
	if _, err := h.svc.ProcessInbox(context.Background(), 10); err != nil || len(h.notifier.events) != 0 {
		t.Fatalf("I-53 stale push must be ignored without notifying, notified=%d err=%v", len(h.notifier.events), err)
	}

	h.notifier.err = errors.New("downstream broken")
	dlqBody := strings.ReplaceAll(`{"installation":{"id":777},"repository":{"full_name":"acme/svc"},"ref":"refs/heads/main","after":"`+authHead+`"}`, "777", h.install)
	dlqReq := httptest.NewRequest(http.MethodPost, constants.EndpointSourceControlGitHubWebhook, strings.NewReader(dlqBody))
	dlqReq.RemoteAddr = "198.51.100.12:12345"
	dlqReq.Header.Set("X-GitHub-Delivery", "ev-dlq-1")
	dlqReq.Header.Set("X-GitHub-Event", "push")
	dlqReq.Header.Set("X-GitHub-Hook-Installation-Target-Id", h.install)
	dlqReq.Header.Set("X-GitHub-Hook-Timestamp", ts)
	dlqReq.Header.Set("X-Hub-Signature-256", signGitHubPayload("wh-secret-val", []byte(dlqBody)))
	dlqRec := httptest.NewRecorder()
	h.mux.ServeHTTP(dlqRec, dlqReq)
	if dlqRec.Code != http.StatusAccepted {
		t.Fatalf("dlq event expected 202, got %d", dlqRec.Code)
	}
	for attempt := 0; attempt < 5; attempt++ {
		if _, pErr := h.svc.ProcessInbox(context.Background(), 10); pErr == nil {
			t.Fatalf("expected error on attempt %d", attempt+1)
		}
	}

	dlqListRec := doAuthJSON(h.mux, http.MethodGet, constants.EndpointSourceControlWebhookDLQ, "", "", nil)
	if dlqListRec.Code != http.StatusOK {
		t.Fatalf("GET /webhooks/dead-letter failed: %d %s", dlqListRec.Code, dlqListRec.Body.String())
	}
	var dlqListEnv struct {
		Data []contracts.DeadLetterItem `json:"data"`
	}
	_ = json.Unmarshal(dlqListRec.Body.Bytes(), &dlqListEnv)
	if len(dlqListEnv.Data) != 1 || dlqListEnv.Data[0].DeliveryID != "ev-dlq-1" || dlqListEnv.Data[0].Attempts != 5 {
		t.Fatalf("unexpected DLQ list: %+v", dlqListEnv.Data)
	}
	dlqID := dlqListEnv.Data[0].ID

	if badUUID := doAuthJSON(h.mux, http.MethodPost, "/api/v1/source-control/webhooks/dead-letter/not-a-uuid/replay", "k-bad-uuid", "", nil); badUUID.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid DLQ UUID, got %d", badUUID.Code)
	}

	h.authz.set("tenant-b", "mallory", true, true)
	if crossStatus := doAuthJSON(h.mux, http.MethodGet, "/api/v1/source-control/repositories/"+h.repoID+"/local/status", "", "", nil); crossStatus.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant /local/status, got %d", crossStatus.Code)
	}
	if crossDLQ := doAuthJSON(h.mux, http.MethodPost, "/api/v1/source-control/webhooks/dead-letter/"+dlqID+"/replay", "k-cross-dlq", "", nil); crossDLQ.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-tenant DLQ replay, got %d", crossDLQ.Code)
	}
	h.authz.set(h.tenant, "user-2", true, true)
	if crossUserStatus := doAuthJSON(h.mux, http.MethodGet, "/api/v1/source-control/repositories/"+h.repoID+"/local/status", "", "", nil); crossUserStatus.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for user-2 before cloning own workspace, got %d", crossUserStatus.Code)
	}
	user2Clone := doAuthJSON(h.mux, http.MethodPost, "/api/v1/source-control/repositories/"+h.repoID+"/local/clone", "k-u2-clone", "", map[string]any{"branch": "main"})
	if user2Clone.Code != http.StatusAccepted {
		t.Fatalf("user-2 clone failed: %d", user2Clone.Code)
	}
	h.authz.set(h.tenant, "user-1", true, true)

	h.notifier.err = nil
	replayRec := doAuthJSON(h.mux, http.MethodPost, "/api/v1/source-control/webhooks/dead-letter/"+dlqID+"/replay", "k-replay-1", "", nil)
	if replayRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 replay, got %d %s", replayRec.Code, replayRec.Body.String())
	}
	if n, err := h.svc.ProcessInbox(context.Background(), 10); err != nil || n != 1 {
		t.Fatalf("expected replayed webhook processed cleanly, n=%d err=%v", n, err)
	}

	staleStarted := h.now.Add(-2 * time.Hour)
	staleView, err := h.svc.EnqueueLocalGit(context.Background(), contracts.LocalGitCommand{
		TenantID: h.tenant, Actor: "user-1", RepositoryID: h.repoID,
		Operation: contracts.LocalOpFetch, IdempotencyKey: "k-stale-run",
	})
	if err != nil {
		t.Fatalf("EnqueueLocalGit stale seed failed: %v", err)
	}
	_ = h.repo.RunTenant(context.Background(), h.tenant, func(ctx context.Context) error {
		job, gErr := h.repo.GetJob(ctx, h.tenant, staleView.JobID)
		if gErr != nil {
			return gErr
		}
		job.Status = contracts.JobRunning
		job.Version++
		job.StartedAt = &staleStarted
		job.UpdatedAt = staleStarted
		return h.repo.UpdateJob(ctx, job)
	})
	if _, err := h.svc.ProcessQueuedJobs(context.Background(), 10); err != nil {
		t.Fatalf("ProcessQueuedJobs stale recovery failed: %v", err)
	}
	staleJobDet := doAuthJSON(h.mux, http.MethodGet, "/api/v1/source-control/local/jobs/"+staleView.JobID, "", "", nil)
	if staleJobDet.Code != http.StatusOK || !strings.Contains(staleJobDet.Body.String(), `"status":"FAILED"`) {
		t.Fatalf("expected stale RUNNING job recovered to FAILED, got %d %s", staleJobDet.Code, staleJobDet.Body.String())
	}

	rows, qErr := h.pool.Query("SELECT event_type, payload::text FROM source_control_integration.source_control_outbox WHERE tenant_id = $1", h.tenant)
	if qErr != nil {
		t.Fatalf("query outbox: %v", qErr)
	}
	defer rows.Close()
	seenTypes := map[string]bool{}
	var hasFailedOutcome bool
	for rows.Next() {
		var evType, payloadRaw string
		var payload contracts.AuditPayload
		if err := rows.Scan(&evType, &payloadRaw); err != nil || json.Unmarshal([]byte(payloadRaw), &payload) != nil {
			t.Fatalf("scan outbox row: %v", err)
		}
		seenTypes[evType] = true
		if payload.Outcome == contracts.OutcomeFailure {
			hasFailedOutcome = true
		}
	}
	for _, want := range []string{contracts.EventWebhookDeadLettered, contracts.EventWebhookReplayed, contracts.EventLocalGitJobFailed, contracts.EventPushObserved} {
		if !seenTypes[want] {
			t.Fatalf("missing expected audit event %s in outbox %v", want, seenTypes)
		}
	}
	if !hasFailedOutcome {
		t.Fatal("expected failed-action audit payload with outcome=failure")
	}
}
