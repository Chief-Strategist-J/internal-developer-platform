/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMMITS & WORKFLOWS REST E2E TESTS (5.D, 5.E, 5.F)

 1. Role:
    - End-to-end verification of Commit Explorer (5.D), CI/CD Explorer (5.E), CI/CD Actions (5.F), RBAC ActionExecute,
    Idempotency-Key ledger transitions, typed workflow_dispatch YAML validation, 64-bit string serialization,
    302 redirect credential stripping, secret scrubbing in logs, I-147 oversize/zip-bomb protection, H-31 error mapping,
    ci_runs correlation on cancel, and outbox audit emission.
 2. Invariants:
    - Zero external network calls (local httptest GitHub + CDN servers only); zero mid-function comments below this header.
*/
package tests

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/adapters"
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

const (
	testCommitSHA        = "abcdef1234567890abcdef1234567890abcdef12"
	testWorkflowID       = "9007199254740993"
	testInactiveWfID     = "9007199254740998"
	testRunID            = "9007199254740994"
	testJobID            = "9007199254740995"
	testArtifactID       = "9007199254740996"
	testArtifactSize     = int64(9007199254740997)
	testRunNumber        = int64(9007199254740999)
	testValidWorkflowYML = "name: Deploy\non:\n  workflow_dispatch:\n    inputs:\n      env:\n        type: choice\n        required: true\n        options:\n          - staging\n          - prod\n      dry_run:\n        type: boolean\n        default: false\n      replicas:\n        type: number\n        default: 2\n      note:\n        type: string\n        required: false\njobs:\n  run:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo ok\n"
)

type roleScopedAuthz struct {
	tenantID  string
	allowExec bool
}

func (a roleScopedAuthz) Check(_ context.Context, req authz.CheckRequest) (authz.Decision, *kernel.PortError) {
	if req.Action == string(authz.ActionExecute) && !a.allowExec {
		return authz.DecisionDeny, nil
	}
	return authz.DecisionPermit, nil
}

func (a roleScopedAuthz) AuthenticateAndAuthorizeHTTP(_ context.Context, tok string, route authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	if tok == "" {
		return nil, kernel.NewPortError(kernel.PortErrorCredential, "missing token", nil)
	}
	if route.Action == authz.ActionExecute && !a.allowExec {
		return nil, sharedErrors.NewForbiddenError("execute denied")
	}
	return &authz.SubjectContext{ID: "user-1", TenantID: a.tenantID, Roles: []string{"developer"}}, nil
}

func (roleScopedAuthz) VerifyImpersonation(context.Context, bool, bool, bool) error { return nil }
func (roleScopedAuthz) VerifyDelegationScope(context.Context, bool, string, string) error {
	return nil
}

type explorerServerState struct {
	mu                 sync.Mutex
	cdnHost            string
	oversizeDiff       bool
	zipBombLogs        bool
	rerunStatus        int
	cancelStatus       int
	dispatchStatus     int
	lastCommitsQuery   string
	lastTreePath       string
	contentStatus      int
	contentBody        string
	treeStatus         int
	treeBody           string
	levelBodies        map[string]string
	levelStatus        map[string]int
	levelCalls         int
	rerunCalls         int
	cancelCalls        int
	dispatchCalls      int
	cdnReceivedAuthHdr bool
}

type explorerFixture struct {
	mux     *http.ServeMux
	repo    *adapters.PostgresAdapter
	pool    *sql.DB
	tenant  string
	svc     *service.SourceControlService
	cfg     contracts.Config
	state   *explorerServerState
	repoID  string
	baseURL string
}

func buildTestZipArchive(entries map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return buf.Bytes()
}

func newExplorerMockServers(t *testing.T) (*httptest.Server, *httptest.Server, *explorerServerState) {
	t.Helper()
	st := &explorerServerState{}
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.mu.Lock()
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-API-Key") != "" {
			st.cdnReceivedAuthHdr = true
		}
		bomb := st.zipBombLogs
		st.mu.Unlock()
		if bomb {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(buildTestZipArchive(map[string]string{
				"job/big.txt": strings.Repeat("Z", 1024*128),
			}))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buildTestZipArchive(map[string]string{
			"1_build.txt": "line1 ghp_secret1234567890abcdef Bearer tok999\n-----BEGIN " + "RSA PRIVATE KEY-----\nABC\n-----END RSA PRIVATE KEY-----\nline2 ok",
		}))
	}))
	t.Cleanup(cdn.Close)
	parsedCDN, _ := url.Parse(cdn.URL)
	st.cdnHost = parsedCDN.Host

	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/user" || r.URL.Path == "/user/orgs":
			w.Header().Set("X-OAuth-Scopes", "repo, workflow, admin:repo_hook")
			if r.URL.Path == "/user/orgs" {
				_, _ = w.Write([]byte(`[{"id":1,"login":"acme-org","description":"Acme"}]`))
				return
			}
			_, _ = w.Write([]byte(`{"id":1,"login":"bot"}`))
		case r.URL.Path == "/orgs/acme-org/repos":
			_, _ = w.Write([]byte(`[{"id":10,"name":"svc","full_name":"acme-org/svc","default_branch":"main","owner":{"login":"acme-org"},"permissions":{"pull":true,"push":true,"admin":true}}]`))
		case r.URL.Path == "/repos/acme-org/svc":
			_, _ = w.Write([]byte(`{"id":10,"name":"svc","full_name":"acme-org/svc","default_branch":"main","owner":{"login":"acme-org"},"permissions":{"pull":true,"push":true,"admin":true}}`))
		case strings.HasPrefix(r.URL.Path, "/repos/acme-org/svc/contents/Dockerfile") || strings.HasPrefix(r.URL.Path, "/repos/acme-org/svc/contents/svc/") || strings.HasPrefix(r.URL.Path, "/repos/acme-org/svc/contents/docker-compose") || strings.HasPrefix(r.URL.Path, "/repos/acme-org/svc/contents/compose"):
			st.mu.Lock()
			code, body := st.contentStatus, st.contentBody
			st.mu.Unlock()
			if code != 0 {
				w.WriteHeader(code)
			}
			_, _ = w.Write([]byte(body))
		case strings.HasPrefix(r.URL.Path, "/repos/acme-org/svc/git/trees/"):
			st.mu.Lock()
			st.lastTreePath = r.URL.EscapedPath()
			code, body := st.treeStatus, st.treeBody
			if r.URL.Query().Get("recursive") == "" {
				sha := strings.TrimPrefix(r.URL.Path, "/repos/acme-org/svc/git/trees/")
				st.levelCalls++
				code, body = st.levelStatus[sha], st.levelBodies[sha]
			}
			st.mu.Unlock()
			if code != 0 {
				w.WriteHeader(code)
			}
			_, _ = w.Write([]byte(body))
		case r.URL.Path == "/repos/acme-org/svc/commits":
			st.mu.Lock()
			st.lastCommitsQuery = r.URL.RawQuery
			st.mu.Unlock()
			_, _ = fmt.Fprintf(w, `[{"sha":"%s","html_url":"https://gh/c","commit":{"message":"init","author":{"name":"alice","date":"2026-01-01T00:00:00Z"}}}]`, testCommitSHA)
		case r.URL.Path == "/repos/acme-org/svc/commits/"+testCommitSHA:
			st.mu.Lock()
			oversize := st.oversizeDiff
			st.mu.Unlock()
			if strings.Contains(r.Header.Get("Accept"), "diff") {
				w.Header().Set("Content-Type", "text/plain")
				if oversize {
					_, _ = w.Write([]byte(strings.Repeat("D", 4096)))
					return
				}
				_, _ = w.Write([]byte("diff --git a/a b/a\n+hello\n"))
				return
			}
			_, _ = fmt.Fprintf(w, `{
				"sha":"%s","html_url":"https://gh/c",
				"commit":{"message":"feat","author":{"name":"alice","date":"2026-01-01T00:00:00Z"}},
				"parents":[{"sha":"1111111"}],
				"stats":{"additions":3,"deletions":1,"total":4},
				"files":[
					{"sha":"f1","filename":"go.mod","status":"modified","additions":2,"deletions":0,"changes":2,"patch":"@@"},
					{"sha":"f2","filename":"main.go","status":"modified","additions":1,"deletions":1,"changes":2,"patch":"@@"}
				]
			}`, testCommitSHA)
		case r.URL.Path == "/repos/acme-org/svc/commits/"+testCommitSHA+"/pulls":
			_, _ = w.Write([]byte(`[{"id":42,"number":12,"title":"PR 12","state":"open","html_url":"https://gh/pr/12","draft":false,"head":{"ref":"feat","sha":"abc1234"},"base":{"ref":"main","sha":"def5678"}}]`))
		case r.URL.Path == "/repos/acme-org/svc/actions/workflows":
			_, _ = fmt.Fprintf(w, `{"total_count":2,"workflows":[
				{"id":%s,"name":"Deploy","path":".github/workflows/deploy.yml","state":"active","html_url":"https://gh/wf/1"},
				{"id":%s,"name":"Old","path":".github/workflows/old.yml","state":"disabled_manually","html_url":"https://gh/wf/2"}
			]}`, testWorkflowID, testInactiveWfID)
		case r.URL.Path == "/repos/acme-org/svc/actions/workflows/"+testWorkflowID:
			_, _ = fmt.Fprintf(w, `{"id":%s,"name":"Deploy","path":".github/workflows/deploy.yml","state":"active","html_url":"https://gh/wf/1"}`, testWorkflowID)
		case r.URL.Path == "/repos/acme-org/svc/actions/workflows/"+testInactiveWfID:
			_, _ = fmt.Fprintf(w, `{"id":%s,"name":"Old","path":".github/workflows/old.yml","state":"disabled_manually","html_url":"https://gh/wf/2"}`, testInactiveWfID)
		case r.URL.Path == "/repos/acme-org/svc/contents/.github/workflows/deploy.yml":
			enc := base64.StdEncoding.EncodeToString([]byte(testValidWorkflowYML))
			_, _ = fmt.Fprintf(w, `{"name":"deploy.yml","path":".github/workflows/deploy.yml","encoding":"base64","size":%d,"content":%q}`, len(testValidWorkflowYML), enc)
		case r.URL.Path == "/repos/acme-org/svc/actions/workflows/"+testWorkflowID+"/dispatches":
			st.mu.Lock()
			st.dispatchCalls++
			code := st.dispatchStatus
			st.mu.Unlock()
			if code != 0 {
				w.WriteHeader(code)
				_, _ = w.Write([]byte(`{"message":"dispatch error"}`))
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs" || r.URL.Path == "/repos/acme-org/svc/actions/workflows/"+testWorkflowID+"/runs":
			_, _ = fmt.Fprintf(w, `{"total_count":1,"workflow_runs":[{"id":%s,"workflow_id":%s,"name":"Deploy","status":"completed","conclusion":"success","event":"push","head_branch":"main","head_sha":"%s","run_number":%d,"run_attempt":1,"actor":{"login":"alice"},"html_url":"https://gh/run/1"}]}`, testRunID, testWorkflowID, testCommitSHA, testRunNumber)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID:
			_, _ = fmt.Fprintf(w, `{"id":%s,"workflow_id":%s,"name":"Deploy","status":"completed","conclusion":"success","event":"push","head_branch":"main","head_sha":"%s","run_number":%d,"run_attempt":1,"actor":{"login":"alice"},"html_url":"https://gh/run/1"}`, testRunID, testWorkflowID, testCommitSHA, testRunNumber)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID+"/jobs":
			_, _ = fmt.Fprintf(w, `{"total_count":1,"jobs":[{"id":%s,"run_id":%s,"name":"build","status":"completed","conclusion":"success","runner_name":"ubuntu","steps":[{"name":"Checkout","status":"completed","conclusion":"success","number":1}]}]}`, testJobID, testRunID)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID+"/artifacts":
			_, _ = fmt.Fprintf(w, `{"total_count":1,"artifacts":[{"id":%s,"name":"dist","size_in_bytes":%d,"expired":false,"archive_download_url":"https://secret.sas.example.com/tok=xyz"}]}`, testArtifactID, testArtifactSize)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID+"/logs":
			http.Redirect(w, r, cdn.URL+"/logs.zip?sig=secret-sas", http.StatusFound)
		case r.URL.Path == "/repos/acme-org/svc/actions/jobs/"+testJobID+"/logs":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("job step ghp_jobsecret123 Bearer abc"))
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID+"/rerun":
			st.mu.Lock()
			st.rerunCalls++
			code := st.rerunStatus
			st.mu.Unlock()
			if code != 0 {
				w.WriteHeader(code)
				_, _ = w.Write([]byte(`{"message":"upstream issue"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID+"/rerun-failed-jobs":
			w.WriteHeader(http.StatusCreated)
		case r.URL.Path == "/repos/acme-org/svc/actions/runs/"+testRunID+"/cancel":
			st.mu.Lock()
			st.cancelCalls++
			code := st.cancelStatus
			st.mu.Unlock()
			if code != 0 {
				w.WriteHeader(code)
				_, _ = w.Write([]byte(`{"message":"cancel err"}`))
				return
			}
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		}
	}))
	t.Cleanup(gh.Close)
	return gh, cdn, st
}

func newExplorerFixture(t *testing.T, allowExec bool) explorerFixture {
	t.Helper()
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)

	ghSrv, _, st := newExplorerMockServers(t)
	pool := sciOpenReady(t)
	tenant := sciUniqueTenant(t, "tenant-a")
	cfg, _ := testHostConfig(t, ghSrv.URL, tenant)
	cfg.MaxDiffBytes = 1024
	cfg.MaxLogBytes = 4096
	cfg.MaxLogArchiveBytes = 16384
	cfg.MaxLogArchiveEntries = 16
	cfg.MaxLogUncompressedBytes = 16384
	cfg.LogDownloadAllowedHosts = []string{st.cdnHost}

	secrets := newMemSecretStore()
	_, _ = secrets.Store(context.Background(), tenant, "gh-tok", contracts.NewCredential("valid-token"))
	ghClient := githubclient.NewClient(githubclient.Config{
		AllowInsecureLoopback: true,
		Timeout:               5 * time.Second,
		MaxDiffBytes:          cfg.MaxDiffBytes,
		LogDownload: githubclient.LogDownloadConfig{
			MaxLogBytes:          cfg.MaxLogBytes,
			MaxArchiveBytes:      cfg.MaxLogArchiveBytes,
			MaxArchiveEntries:    cfg.MaxLogArchiveEntries,
			MaxUncompressedBytes: cfg.MaxLogUncompressedBytes,
			AllowedHosts:         cfg.LogDownloadAllowedHosts,
		},
	})
	repo := adapters.NewPostgresAdapter(pool)
	ghAdapter := adapters.NewGitHubAdapter(cfg, ghClient)
	svc := service.NewSourceControlService(service.Deps{
		Repo: repo, Providers: adapters.NewRegistryAdapter(cfg, ghAdapter), Secrets: secrets,
		Trees: adapters.NewTreeCacheAdapter(), Guard: adapters.NewNetworkGuard(nil, true), Runtime: contracts.DefaultRuntime(), Config: cfg,
	})
	rbacMW := middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: tenant, allowExec: allowExec})
	idempMW := middlewaretest.NewIdempotencyMiddlewareWithConfig(apiCfg)
	mux := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(svc, cfg), rbacMW, idempMW).RegisterRoutes(mux)

	reg := doAuthJSON(mux, http.MethodPost, constants.EndpointSourceControlConnections, "k-exp-conn", "", struct {
		Provider       string            `json:"provider"`
		Name           string            `json:"name"`
		BaseURL        string            `json:"baseUrl"`
		AuthScheme     string            `json:"authScheme"`
		CredentialRefs map[string]string `json:"credentialRefs"`
	}{
		Provider: "github", Name: "corp-gh", BaseURL: ghSrv.URL, AuthScheme: "token", CredentialRefs: map[string]string{"token": "sec_gh-tok"},
	})
	if reg.Code != http.StatusCreated {
		t.Fatalf("conn register failed: %d %s", reg.Code, reg.Body.String())
	}
	var regEnv struct {
		Data struct {
			ConnectionID string `json:"connectionId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &regEnv)

	syncRec := doAuthJSON(mux, http.MethodPost, "/api/v1/source-control/connections/"+regEnv.Data.ConnectionID+"/repositories:sync", "k-exp-sync", "", struct {
		Org      string   `json:"org"`
		Purposes []string `json:"purposes"`
	}{Org: "acme-org", Purposes: []string{contracts.PurposeRead, contracts.PurposeCITrigger}})
	if syncRec.Code != http.StatusOK {
		t.Fatalf("repo sync failed: %d %s", syncRec.Code, syncRec.Body.String())
	}
	var syncEnv struct {
		Data []struct {
			RepositoryID string `json:"repositoryId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(syncRec.Body.Bytes(), &syncEnv)
	return explorerFixture{mux: mux, repo: repo, pool: pool, tenant: tenant, svc: svc, cfg: cfg, state: st, repoID: syncEnv.Data[0].RepositoryID, baseURL: ghSrv.URL}
}

func TestREST_CommitWorkflowExplorerSerializationRedactionAndLimits(t *testing.T) {
	f := newExplorerFixture(t, true)

	commitsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits?author=alice&path=go.mod&limit=1", "", "", nil)
	if commitsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 list commits, got %d %s", commitsRec.Code, commitsRec.Body.String())
	}
	f.state.mu.Lock()
	q := f.state.lastCommitsQuery
	f.state.mu.Unlock()
	if !strings.Contains(q, "author=alice") || !strings.Contains(q, "path=go.mod") {
		t.Fatalf("expected declared commit filters forwarded, got %q", q)
	}

	commitRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits/"+testCommitSHA, "", "", nil)
	if commitRec.Code != http.StatusOK || !strings.Contains(commitRec.Body.String(), `"additions":3`) {
		t.Fatalf("expected 200 commit detail, got %d %s", commitRec.Code, commitRec.Body.String())
	}

	filesRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits/"+testCommitSHA+"/files?limit=1", "", "", nil)
	if filesRec.Code != http.StatusOK || !strings.Contains(filesRec.Body.String(), `"hasMore":true`) {
		t.Fatalf("expected 200 commit files page 1 with hasMore=true, got %d %s", filesRec.Code, filesRec.Body.String())
	}

	prsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits/"+testCommitSHA+"/pull-requests", "", "", nil)
	if prsRec.Code != http.StatusOK || !strings.Contains(prsRec.Body.String(), `"PR 12"`) {
		t.Fatalf("expected 200 commit pull-requests, got %d %s", prsRec.Code, prsRec.Body.String())
	}

	commitWfRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits/"+testCommitSHA+"/workflows", "", "", nil)
	if commitWfRec.Code != http.StatusOK || !strings.Contains(commitWfRec.Body.String(), `"`+testRunID+`"`) {
		t.Fatalf("expected 200 commit workflows, got %d %s", commitWfRec.Code, commitWfRec.Body.String())
	}

	diffRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits/"+testCommitSHA+"/diff", "", "", nil)
	if diffRec.Code != http.StatusOK || !strings.Contains(diffRec.Body.String(), "diff --git") {
		t.Fatalf("expected 200 commit diff, got %d %s", diffRec.Code, diffRec.Body.String())
	}

	wfsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflows", "", "", nil)
	if wfsRec.Code != http.StatusOK || !strings.Contains(wfsRec.Body.String(), `"workflowId":"`+testWorkflowID+`"`) {
		t.Fatalf("expected string 64-bit workflowId in workflows response, got %d %s", wfsRec.Code, wfsRec.Body.String())
	}

	runsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs?workflowId="+testWorkflowID+"&branch=main&status=completed&event=push&sha="+testCommitSHA, "", "", nil)
	if runsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 filtered workflow runs, got %d %s", runsRec.Code, runsRec.Body.String())
	}
	runsBody := runsRec.Body.String()
	for _, mustStr := range []string{`"runId":"` + testRunID + `"`, `"workflowId":"` + testWorkflowID + `"`, fmt.Sprintf(`"runNumber":"%d"`, testRunNumber)} {
		if !strings.Contains(runsBody, mustStr) {
			t.Fatalf("expected 64-bit JSON string field %s in %s", mustStr, runsBody)
		}
	}

	runRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID, "", "", nil)
	if runRec.Code != http.StatusOK {
		t.Fatalf("expected 200 get workflow run, got %d %s", runRec.Code, runRec.Body.String())
	}

	jobsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID+"/jobs", "", "", nil)
	if jobsRec.Code != http.StatusOK || !strings.Contains(jobsRec.Body.String(), `"jobId":"`+testJobID+`"`) || !strings.Contains(jobsRec.Body.String(), `"Checkout"`) {
		t.Fatalf("expected 200 jobs with steps and string jobId, got %d %s", jobsRec.Code, jobsRec.Body.String())
	}

	artRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID+"/artifacts", "", "", nil)
	if artRec.Code != http.StatusOK {
		t.Fatalf("expected 200 artifacts, got %d %s", artRec.Code, artRec.Body.String())
	}
	artBody := artRec.Body.String()
	if strings.Contains(artBody, "secret.sas.example.com") || strings.Contains(artBody, "tok=xyz") || !strings.Contains(artBody, fmt.Sprintf(`"sizeInBytes":"%d"`, testArtifactSize)) {
		t.Fatalf("artifacts leaked SAS URL or missed string sizeInBytes: %s", artBody)
	}

	logsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID+"/logs", "", "", nil)
	if logsRec.Code != http.StatusOK {
		t.Fatalf("expected 200 run logs, got %d %s", logsRec.Code, logsRec.Body.String())
	}
	logsBody := logsRec.Body.String()
	f.state.mu.Lock()
	leakedAuth := f.state.cdnReceivedAuthHdr
	f.state.mu.Unlock()
	if leakedAuth {
		t.Fatalf("Authorization/Cookie header leaked across 302 CDN redirect")
	}
	for _, forbidden := range []string{"ghp_secret1234567890abcdef", "tok999", "BEGIN RSA PRIVATE KEY"} {
		if strings.Contains(logsBody, forbidden) {
			t.Fatalf("expected secret %q redacted in logs: %s", forbidden, logsBody)
		}
	}

	jobLogsRec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID+"/logs?jobId="+testJobID, "", "", nil)
	if jobLogsRec.Code != http.StatusOK || strings.Contains(jobLogsRec.Body.String(), "ghp_jobsecret123") {
		t.Fatalf("expected 200 redacted job logs, got %d %s", jobLogsRec.Code, jobLogsRec.Body.String())
	}

	f.state.mu.Lock()
	f.state.oversizeDiff = true
	f.state.zipBombLogs = true
	f.state.mu.Unlock()
	if r := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/commits/"+testCommitSHA+"/diff", "", "", nil); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 I-147 on oversized diff, got %d %s", r.Code, r.Body.String())
	}
	if r := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID+"/logs", "", "", nil); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 I-147 on zip-bomb logs, got %d %s", r.Code, r.Body.String())
	}
}

func TestREST_CommitWorkflowInputValidationAndUndeclaredQueryParams(t *testing.T) {
	f := newExplorerFixture(t, true)
	invalidPaths := []string{
		"/api/v1/source-control/repositories/" + f.repoID + "/commits/badsha!",
		"/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs/0",
		"/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs/not-a-number",
		"/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs/" + testRunID + "/logs?jobId=0",
		"/api/v1/source-control/repositories/" + f.repoID + "/workflows?undeclared=1",
		"/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs?bogus=1",
		"/api/v1/source-control/repositories/" + f.repoID + "/commits/" + testCommitSHA + "/files?bogus=1",
	}
	for _, p := range invalidPaths {
		if r := doAuthJSON(f.mux, http.MethodGet, p, "", "", nil); r.Code != http.StatusBadRequest {
			t.Fatalf("GET %s expected 400 VALIDATION_FAILED, got %d %s", p, r.Code, r.Body.String())
		}
	}
}

func TestREST_WorkflowDispatchValidationIdempotencyCancelAndRBAC(t *testing.T) {
	f := newExplorerFixture(t, true)
	dispatchPath := "/api/v1/source-control/repositories/" + f.repoID + "/workflows/" + testWorkflowID + "/dispatch"
	inactivePath := "/api/v1/source-control/repositories/" + f.repoID + "/workflows/" + testInactiveWfID + "/dispatch"

	if r := doAuthJSON(f.mux, http.MethodPost, dispatchPath, "", "", struct {
		Ref string `json:"ref"`
	}{Ref: "main"}); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on missing Idempotency-Key, got %d", r.Code)
	}

	invalidDispatches := []struct {
		name   string
		path   string
		ref    string
		inputs map[string]string
	}{
		{"inactiveWorkflow", inactivePath, "main", map[string]string{}},
		{"missingRequired", dispatchPath, "main", map[string]string{}},
		{"badChoice", dispatchPath, "main", map[string]string{"env": "qa"}},
		{"badBoolean", dispatchPath, "main", map[string]string{"env": "staging", "dry_run": "yes"}},
		{"badNumber", dispatchPath, "main", map[string]string{"env": "staging", "replicas": "many"}},
		{"unknownInput", dispatchPath, "main", map[string]string{"env": "staging", "extra": "x"}},
		{"badRef", dispatchPath, "bad..ref", map[string]string{"env": "staging"}},
	}
	for idx, tc := range invalidDispatches {
		expected := http.StatusUnprocessableEntity
		if tc.name == "badRef" {
			expected = http.StatusBadRequest
		}
		rec := doAuthJSON(f.mux, http.MethodPost, tc.path, fmt.Sprintf("k-inv-%d", idx), "", struct {
			Ref    string            `json:"ref"`
			Inputs map[string]string `json:"inputs"`
		}{Ref: tc.ref, Inputs: tc.inputs})
		if rec.Code != expected {
			t.Fatalf("dispatch %s expected %d, got %d %s", tc.name, expected, rec.Code, rec.Body.String())
		}
	}

	okDispatch := doAuthJSON(f.mux, http.MethodPost, dispatchPath, "k-disp-ok", "", struct {
		Ref    string            `json:"ref"`
		Inputs map[string]string `json:"inputs"`
	}{Ref: "main", Inputs: map[string]string{"env": "prod", "dry_run": "true", "replicas": "3"}})
	if okDispatch.Code != http.StatusAccepted || !strings.Contains(okDispatch.Body.String(), `"operationId"`) {
		t.Fatalf("expected 202 workflow dispatch, got %d %s", okDispatch.Code, okDispatch.Body.String())
	}

	rerunPath := "/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs/" + testRunID + "/rerun"
	if r := doAuthJSON(f.mux, http.MethodPost, dispatchPath, "k-disp-ok", "", struct {
		Ref    string            `json:"ref"`
		Inputs map[string]string `json:"inputs"`
	}{Ref: "main", Inputs: map[string]string{"env": "staging"}}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on Idempotency-Key param mismatch, got %d %s", r.Code, r.Body.String())
	}

	f.state.mu.Lock()
	f.state.rerunStatus = http.StatusNotFound
	f.state.mu.Unlock()
	reopenCmd := contracts.WorkflowRunActionCommand{
		TenantID: f.tenant, Actor: "user-1", RepositoryID: f.repoID, RunID: testRunID, IdempotencyKey: "k-rerun-reopen",
	}
	if _, rErr := f.svc.RerunWorkflow(context.Background(), reopenCmd); !errors.Is(rErr, contracts.ErrNotFound) {
		t.Fatalf("expected ErrNotFound before side-effect to mark ledger failed, got %v", rErr)
	}
	f.state.mu.Lock()
	f.state.rerunStatus = 0
	f.state.mu.Unlock()
	reopenOut, rErr := f.svc.RerunWorkflow(context.Background(), reopenCmd)
	if rErr != nil || reopenOut.Status != "rerun_requested" {
		t.Fatalf("expected retry of pre-effect failed ledger to succeed, got out=%+v err=%v", reopenOut, rErr)
	}

	f.state.mu.Lock()
	f.state.rerunStatus = http.StatusInternalServerError
	callsBefore := f.state.rerunCalls
	f.state.mu.Unlock()
	uncertain1 := doAuthJSON(f.mux, http.MethodPost, rerunPath, "k-rerun-uncertain", "", nil)
	if uncertain1.Code != http.StatusAccepted || !strings.Contains(uncertain1.Body.String(), `"pending_confirmation"`) {
		t.Fatalf("expected 202 pending_confirmation on upstream 500, got %d %s", uncertain1.Code, uncertain1.Body.String())
	}
	uncertain2 := doAuthJSON(f.mux, http.MethodPost, rerunPath, "k-rerun-uncertain", "", nil)
	f.state.mu.Lock()
	callsAfter := f.state.rerunCalls
	f.state.mu.Unlock()
	if uncertain2.Code != http.StatusAccepted || !strings.Contains(uncertain2.Body.String(), `"pending_confirmation"`) || callsAfter != callsBefore+1 {
		t.Fatalf("expected retry of pending_confirmation not to repeat upstream POST (before=%d after=%d), got %d %s", callsBefore, callsAfter, uncertain2.Code, uncertain2.Body.String())
	}

	f.state.mu.Lock()
	f.state.cancelStatus = http.StatusUnprocessableEntity
	f.state.mu.Unlock()
	cancelPath := "/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs/" + testRunID + "/cancel"
	if r := doAuthJSON(f.mux, http.MethodPost, cancelPath, "k-cancel-422", "", nil); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on vendor 422 per H-31, got %d %s", r.Code, r.Body.String())
	}

	f.state.mu.Lock()
	f.state.cancelStatus = 0
	f.state.mu.Unlock()
	now := time.Now().UTC()
	bindingID, bindingPub := sciNewPrefixed(t, contracts.IDPrefixBinding)
	runID, runPub := sciNewPrefixed(t, contracts.IDPrefixRun)
	extID, _ := sciNewPrefixed(t, contracts.IDPrefixRun)
	binding := contracts.CIBinding{
		ID: bindingID, PublicID: bindingPub, TenantID: f.tenant, RepositoryID: f.repoID,
		CISystem: "github-actions", PipelineRef: "deploy.yml", DefaultRef: "main", Version: 1, CreatedAt: now,
	}
	ciRun := contracts.CIRun{
		ID: runID, PublicID: runPub, TenantID: f.tenant, BindingID: bindingPub,
		RepositoryID: f.repoID, Ref: "main", CommitSHA: testCommitSHA, IdempotencyKey: "k-ci",
		ProviderRunID: testRunID, URL: "https://gh/run/1", State: contracts.RunRunning,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := f.repo.RunTenant(context.Background(), f.tenant, func(ctx context.Context) error {
		if err := f.repo.InsertBinding(ctx, binding); err != nil {
			return err
		}
		if err := f.repo.InsertRun(ctx, ciRun); err != nil {
			return err
		}
		return f.repo.PutExternalID(ctx, contracts.ExternalID{
			ID: extID, TenantID: f.tenant, OwnerKind: contracts.OwnerRun, OwnerID: ciRun.PublicID,
			System: "github", Kind: contracts.ExternalRun, ExternalID: f.repoID + "/" + testRunID, CreatedAt: now,
		})
	}); err != nil {
		t.Fatalf("seed ci_run/external_id failed: %v", err)
	}
	cancelOK := doAuthJSON(f.mux, http.MethodPost, cancelPath, "k-cancel-ok", "", nil)
	if cancelOK.Code != http.StatusAccepted {
		t.Fatalf("expected 202 cancel, got %d %s", cancelOK.Code, cancelOK.Body.String())
	}
	var updatedRun contracts.CIRun
	if err := f.repo.RunTenant(context.Background(), f.tenant, func(ctx context.Context) error {
		var rErr error
		updatedRun, rErr = f.repo.GetRun(ctx, f.tenant, ciRun.PublicID)
		return rErr
	}); err != nil || updatedRun.State != contracts.RunCancelled {
		t.Fatalf("expected correlated ci_runs row cancelled, got state=%q err=%v", updatedRun.State, err)
	}

	rerunFailedPath := "/api/v1/source-control/repositories/" + f.repoID + "/workflow-runs/" + testRunID + "/rerun-failed"
	if r := doAuthJSON(f.mux, http.MethodPost, rerunFailedPath, "k-rerun-failed", "", nil); r.Code != http.StatusAccepted {
		t.Fatalf("expected 202 rerun-failed, got %d %s", r.Code, r.Body.String())
	}
	var cancelAudits int
	if err := f.pool.QueryRow("SELECT COUNT(*) FROM source_control_integration.source_control_outbox WHERE tenant_id = $1 AND event_type = $2", f.tenant, contracts.EventWorkflowRunCancelled).Scan(&cancelAudits); err != nil {
		t.Fatalf("count outbox audit events: %v", err)
	}
	if cancelAudits == 0 {
		t.Fatalf("expected %s outbox audit event to be emitted", contracts.EventWorkflowRunCancelled)
	}

	f.state.mu.Lock()
	f.state.rerunStatus = http.StatusUnauthorized
	f.state.mu.Unlock()
	if r := doAuthJSON(f.mux, http.MethodPost, rerunPath, "k-rerun-h31", "", nil); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 H-31 on vendor 401, got %d %s", r.Code, r.Body.String())
	}

	roFixture := newExplorerFixture(t, false)
	if r := doAuthJSON(roFixture.mux, http.MethodGet, "/api/v1/source-control/repositories/"+roFixture.repoID+"/workflows", "", "", nil); r.Code != http.StatusOK {
		t.Fatalf("expected ActionRead permitted for read-only role, got %d %s", r.Code, r.Body.String())
	}
	roRerunPath := "/api/v1/source-control/repositories/" + roFixture.repoID + "/workflow-runs/" + testRunID + "/rerun"
	if r := doAuthJSON(roFixture.mux, http.MethodPost, roRerunPath, "k-ro-deny", "", nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 ActionExecute denied for read-only role, got %d %s", r.Code, r.Body.String())
	}

	noIdempMux := http.NewServeMux()
	restv1.NewSourceControlRouter(
		restv1.NewSourceControlHandler(f.svc, f.cfg),
		middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: f.tenant, allowExec: true}),
		nil,
	).RegisterRoutes(noIdempMux)
	if r := doAuthJSON(noIdempMux, http.MethodPost, "/api/v1/source-control/repositories/"+f.repoID+"/workflow-runs/"+testRunID+"/rerun", "k-no-idemp-mw", "", nil); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed when idempotency middleware is nil on 5.F, got %d %s", r.Code, r.Body.String())
	}
}
