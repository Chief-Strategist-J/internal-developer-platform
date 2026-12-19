/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL API-EC-28 LIMIT VALIDATION TESTS (API-EC-28, AP-50)

 1. Role:
    - Verifies that all 17 paginated source-control-integration REST handlers reject explicit limit > maxPage with 400 VALIDATION_FAILED (#/limit), never silently capping.
 2. Invariants:
    - Uses an in-test SourceControlPort stub; zero external network calls or mid-function comments below this header.
*/
package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/constants"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

type sciStubListPort struct {
	restv1.SourceControlPort
	lastLimit int
}

func (s *sciStubListPort) ListConnections(_ context.Context, q contracts.ListQuery) ([]contracts.Connection, error) {
	s.lastLimit = q.Limit
	return nil, nil
}

func (s *sciStubListPort) ListRepositories(_ context.Context, q contracts.ListQuery) ([]contracts.Repository, error) {
	s.lastLimit = q.Limit
	return nil, nil
}

func (s *sciStubListPort) ListBindings(_ context.Context, q contracts.ListQuery) ([]contracts.CIBinding, error) {
	s.lastLimit = q.Limit
	return nil, nil
}

func (s *sciStubListPort) ListRuns(_ context.Context, q contracts.ListQuery) ([]contracts.CIRun, error) {
	s.lastLimit = q.Limit
	return nil, nil
}

func (s *sciStubListPort) ListOrganizations(_ context.Context, _ contracts.Ref) ([]contracts.Organization, error) {
	return nil, nil
}

func (s *sciStubListPort) ListRemoteRepositories(_ context.Context, _ contracts.Ref, _ string, page contracts.ExplorerPage) ([]contracts.RemoteRepository, error) {
	s.lastLimit = page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListBranches(_ context.Context, q contracts.BranchQuery) ([]contracts.BranchDetail, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListCommits(_ context.Context, q contracts.CommitQuery) ([]contracts.CommitSummary, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListCommitFiles(_ context.Context, _ contracts.CommitRefQuery) ([]contracts.CommitFile, error) {
	return nil, nil
}

func (s *sciStubListPort) ListCommitWorkflowRuns(_ context.Context, q contracts.CommitRefQuery) ([]contracts.WorkflowRunDetail, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListCommitPullRequests(_ context.Context, q contracts.CommitRefQuery) ([]contracts.CommitPullRequest, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListWorkflows(_ context.Context, q contracts.WorkflowListQuery) ([]contracts.Workflow, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListWorkflowRuns(_ context.Context, q contracts.WorkflowRunListQuery) ([]contracts.WorkflowRunDetail, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListWorkflowRunJobs(_ context.Context, q contracts.WorkflowRunQuery) ([]contracts.WorkflowJob, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListWorkflowRunArtifacts(_ context.Context, q contracts.WorkflowRunQuery) ([]contracts.WorkflowArtifact, error) {
	s.lastLimit = q.Page.PerPage
	return nil, nil
}

func (s *sciStubListPort) ListLocalGitJobs(_ context.Context, q contracts.ListQuery) ([]contracts.LocalGitJobView, error) {
	s.lastLimit = q.Limit
	return nil, nil
}

func (s *sciStubListPort) ListDeadLetters(_ context.Context, q contracts.ListQuery) ([]contracts.DeadLetterItem, error) {
	s.lastLimit = q.Limit
	return nil, nil
}

type sciLimitEndpoint struct {
	name    string
	target  string
	handler http.HandlerFunc
}

func sciPaginatedEndpoints(h *restv1.SourceControlHandler) []sciLimitEndpoint {
	return []sciLimitEndpoint{
		{"connections", "/api/v1/source-control/connections", h.HandleListConnections},
		{"repositories", "/api/v1/source-control/repositories", h.HandleListRepositories},
		{"bindings", "/api/v1/source-control/repositories/repo-1/ci-bindings", h.HandleListBindings},
		{"runs", "/api/v1/source-control/ci-bindings/bind-1/runs", h.HandleListRuns},
		{"orgs", "/api/v1/source-control/connections/conn-1/orgs", h.HandleListOrgs},
		{"remote_repos", "/api/v1/source-control/connections/conn-1/remote-repositories?org=acme", h.HandleListRemoteRepos},
		{"branches", "/api/v1/source-control/repositories/repo-1/branches", h.HandleListBranches},
		{"commits", "/api/v1/source-control/repositories/repo-1/commits", h.HandleListCommits},
		{"commit_files", "/api/v1/source-control/repositories/repo-1/commits/abc1234/files", h.HandleListCommitFiles},
		{"commit_workflows", "/api/v1/source-control/repositories/repo-1/commits/abc1234/workflows", h.HandleListCommitWorkflowRuns},
		{"commit_prs", "/api/v1/source-control/repositories/repo-1/commits/abc1234/pull-requests", h.HandleListCommitPullRequests},
		{"workflows", "/api/v1/source-control/repositories/repo-1/workflows", h.HandleListWorkflows},
		{"workflow_runs", "/api/v1/source-control/repositories/repo-1/workflows/runs", h.HandleListWorkflowRuns},
		{"workflow_run_jobs", "/api/v1/source-control/repositories/repo-1/workflows/runs/run-1/jobs", h.HandleListWorkflowRunJobs},
		{"workflow_run_artifacts", "/api/v1/source-control/repositories/repo-1/workflows/runs/run-1/artifacts", h.HandleListWorkflowRunArtifacts},
		{"local_jobs", "/api/v1/source-control/repositories/repo-1/local/jobs", h.HandleLocalJobs},
		{"webhook_dlq", "/api/v1/source-control/webhooks/dlq", h.HandleListWebhookDLQ},
	}
}

func sciCallListHandler(handler http.HandlerFunc, target string) (*httptest.ResponseRecorder, sharedErrors.ProblemDetails) {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	sub := &authz.SubjectContext{ID: "user-1", TenantID: "tenant-1", Roles: []string{"developer"}}
	req = req.WithContext(context.WithValue(req.Context(), middleware.SubjectContextKey, sub))
	rec := httptest.NewRecorder()
	handler(rec, req)
	var prob sharedErrors.ProblemDetails
	_ = json.Unmarshal(rec.Body.Bytes(), &prob)
	return rec, prob
}

func sciTargetWithQuery(base, query string) string {
	sep := "?"
	for i := 0; i < len(base); i++ {
		if base[i] == '?' {
			sep = "&"
			break
		}
	}
	return base + sep + query
}

func TestAPIEC28_AllPaginatedHandlersRejectOverMaxLimit(t *testing.T) {
	apiCfg := config.DefaultAPIConfig()
	apiCfg.Page.CursorSecret = "test-cursor-secret-minimum-32-bytes"
	middleware.ConfigureAPIContract(apiCfg)

	for _, maxPage := range []int{5, 100} {
		cfg := contracts.Config{MaxListLimit: maxPage}
		stub := &sciStubListPort{}
		h := restv1.NewSourceControlHandler(stub, cfg)
		for _, ep := range sciPaginatedEndpoints(h) {
			t.Run(fmtName(maxPage, ep.name, "omitted"), func(t *testing.T) {
				rec, _ := sciCallListHandler(ep.handler, ep.target)
				if rec.Code != http.StatusOK {
					t.Fatalf("omitted limit: want 200, got %d %s", rec.Code, rec.Body.String())
				}
			})
			t.Run(fmtName(maxPage, ep.name, "at_max"), func(t *testing.T) {
				target := sciTargetWithQuery(ep.target, "limit="+itoa(maxPage))
				rec, _ := sciCallListHandler(ep.handler, target)
				if rec.Code != http.StatusOK {
					t.Fatalf("limit=%d: want 200, got %d %s", maxPage, rec.Code, rec.Body.String())
				}
			})
			for _, bad := range []string{itoa(maxPage + 1), "201", "0", "-1", "abc"} {
				t.Run(fmtName(maxPage, ep.name, "bad_"+bad), func(t *testing.T) {
					target := sciTargetWithQuery(ep.target, "limit="+bad)
					rec, prob := sciCallListHandler(ep.handler, target)
					if rec.Code != http.StatusBadRequest || prob.Code != constants.ErrCodeValidationFailed {
						t.Fatalf("limit=%s: want 400 %s, got %d %s (%s)", bad, constants.ErrCodeValidationFailed, rec.Code, prob.Code, rec.Body.String())
					}
					if len(prob.Errors) == 0 || prob.Errors[0].Pointer != "#/limit" {
						t.Fatalf("limit=%s: want errors[].pointer=#/limit, got %+v", bad, prob.Errors)
					}
				})
			}
			t.Run(fmtName(maxPage, ep.name, "bad_cursor"), func(t *testing.T) {
				target := sciTargetWithQuery(ep.target, "cursor=malformed")
				rec, prob := sciCallListHandler(ep.handler, target)
				if rec.Code != http.StatusBadRequest || prob.Code != constants.ErrCodeCursorInvalid {
					t.Fatalf("bad cursor: want 400 %s, got %d %s (%s)", constants.ErrCodeCursorInvalid, rec.Code, prob.Code, rec.Body.String())
				}
			})
		}
	}
}

func fmtName(maxPage int, ep, sub string) string {
	return "max" + itoa(maxPage) + "/" + ep + "/" + sub
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
