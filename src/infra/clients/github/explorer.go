/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB REST V3 EXPLORER & REPO OPERATIONS

 1. Role:
    - Typed GitHub REST API v3 methods for identity, organizations, repositories, branches, commits, compare, protection, PRs, webhooks, and Actions.
 2. Invariants:
    - All responses pass bounded reading and typed JSON unmarshaling; every function <= 30 lines and <= 5 params. Zero inline comments below this header.
*/
package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func pageQuery(page, perPage int) url.Values {
	q := url.Values{}
	if page > 0 {
		q.Set("page", strconv.Itoa(page))
	}
	if perPage > 0 {
		q.Set("per_page", strconv.Itoa(perPage))
	}
	return q
}

func (c *Client) VerifyIdentity(ctx context.Context, opts RequestOptions) (IdentityResult, error) {
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: "/user"})
	if err != nil {
		return IdentityResult{}, err
	}
	user, err := decodeJSON[UserResponse](rep.body)
	if err != nil {
		return IdentityResult{}, err
	}
	var scopes []string
	for _, s := range strings.Split(rep.header.Get("X-OAuth-Scopes"), ",") {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			scopes = append(scopes, trimmed)
		}
	}
	return IdentityResult{Login: user.Login, Scopes: scopes, Header: rep.header}, nil
}

func (c *Client) ListOrganizations(ctx context.Context, opts RequestOptions) ([]Organization, error) {
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: "/user/orgs", query: pageQuery(1, 100)})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Organization](rep.body)
}

func (c *Client) ListAppInstallations(ctx context.Context, opts RequestOptions) ([]Installation, error) {
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: "/app/installations", query: pageQuery(1, 100)})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Installation](rep.body)
}

func (c *Client) ListInstallationRepositories(ctx context.Context, opts RequestOptions, page, perPage int) ([]Repository, error) {
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: "/installation/repositories", query: pageQuery(page, perPage)})
	if err != nil {
		return nil, err
	}
	res, err := decodeJSON[InstallationReposResponse](rep.body)
	return res.Repositories, err
}

func (c *Client) ListOrgRepositories(ctx context.Context, opts RequestOptions, org string, page, perPage int) ([]Repository, error) {
	path := "/orgs/" + url.PathEscape(org) + "/repos"
	if org == "" {
		path = "/user/repos"
	}
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: pageQuery(page, perPage)})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Repository](rep.body)
}

func (c *Client) GetRepository(ctx context.Context, opts RequestOptions, owner, repo string) (Repository, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return Repository{}, err
	}
	return decodeJSON[Repository](rep.body)
}

func (c *Client) ListBranches(ctx context.Context, opts RequestOptions, repo RepoRef, pg PageOptions) ([]Branch, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/branches"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: pageQuery(pg.Page, pg.PerPage)})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]Branch](rep.body)
}

func (c *Client) GetBranch(ctx context.Context, opts RequestOptions, owner, repo, branch string) (Branch, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/branches/" + url.PathEscape(branch)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return Branch{}, err
	}
	return decodeJSON[Branch](rep.body)
}

func (c *Client) ListCommits(ctx context.Context, opts RequestOptions, owner, repo, branch string) ([]CommitItem, error) {
	return c.ListCommitsWithQuery(ctx, opts, RepoRef{Owner: owner, Name: repo}, CommitListQuery{Branch: branch, Page: PageOptions{Page: 1, PerPage: 50}})
}

func commitListQueryParams(q CommitListQuery) url.Values {
	vals := pageQuery(q.Page.Page, q.Page.PerPage)
	for _, kv := range []struct{ k, v string }{
		{"sha", q.Branch}, {"author", q.Author}, {"path", q.Path}, {"since", q.Since}, {"until", q.Until},
	} {
		if kv.v != "" {
			vals.Set(kv.k, kv.v)
		}
	}
	return vals
}

func (c *Client) ListCommitsWithQuery(ctx context.Context, opts RequestOptions, repo RepoRef, q CommitListQuery) ([]CommitItem, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/commits"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: commitListQueryParams(q)})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]CommitItem](rep.body)
}

func (c *Client) GetCommit(ctx context.Context, opts RequestOptions, repo RepoRef, sha string) (CommitDetailResponse, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/commits/" + url.PathEscape(sha)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return CommitDetailResponse{}, err
	}
	return decodeJSON[CommitDetailResponse](rep.body)
}

func (c *Client) GetCommitDiff(ctx context.Context, opts RequestOptions, repo RepoRef, sha string) (string, error) {
	diffOpts := opts
	diffOpts.Headers = map[string]string{"Accept": "application/vnd.github.diff"}
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/commits/" + url.PathEscape(sha)
	rep, err := c.doRaw(ctx, rawCall{opts: diffOpts, method: http.MethodGet, path: path, maxBytes: c.cfg.MaxDiffBytes})
	if err != nil {
		return "", err
	}
	return string(rep.body), nil
}

func (c *Client) ListCommitPullRequests(ctx context.Context, opts RequestOptions, repo RepoRef, sha string, pg PageOptions) ([]CommitPullRequest, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/commits/" + url.PathEscape(sha) + "/pulls"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: pageQuery(pg.Page, pg.PerPage)})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]CommitPullRequest](rep.body)
}

func escapeBaseHead(basehead string) string {
	base, head, ok := strings.Cut(basehead, "...")
	if !ok {
		return url.PathEscape(basehead)
	}
	return url.PathEscape(base) + "..." + url.PathEscape(head)
}

func escapeFilePath(filePath string) string {
	parts := strings.Split(strings.Trim(filePath, "/"), "/")
	escaped := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			escaped = append(escaped, url.PathEscape(part))
		}
	}
	return strings.Join(escaped, "/")
}

func (c *Client) CompareRefs(ctx context.Context, opts RequestOptions, owner, repo, basehead string) (CompareResponse, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/compare/" + escapeBaseHead(basehead)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return CompareResponse{}, err
	}
	return decodeJSON[CompareResponse](rep.body)
}

func (c *Client) GetBranchProtection(ctx context.Context, opts RequestOptions, owner, repo, branch string) (BranchProtectionResponse, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/branches/" + url.PathEscape(branch) + "/protection"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return BranchProtectionResponse{}, err
	}
	return decodeJSON[BranchProtectionResponse](rep.body)
}

func (c *Client) GetRef(ctx context.Context, opts RequestOptions, owner, repo, branch string) (RefResponse, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/git/ref/heads/" + url.PathEscape(branch)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return RefResponse{}, err
	}
	return decodeJSON[RefResponse](rep.body)
}

func (c *Client) ListTree(ctx context.Context, opts RequestOptions, repo RepoRef, ref string) (TreeResponse, error) {
	return c.getTree(ctx, opts, repo, ref, url.Values{"recursive": {"1"}})
}

func (c *Client) ListTreeShallow(ctx context.Context, opts RequestOptions, repo RepoRef, treeSHA string) (TreeResponse, error) {
	return c.getTree(ctx, opts, repo, treeSHA, nil)
}

func (c *Client) getTree(ctx context.Context, opts RequestOptions, repo RepoRef, ref string, query url.Values) (TreeResponse, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/git/trees/" + url.PathEscape(ref)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: query})
	if err != nil {
		return TreeResponse{}, err
	}
	tree, err := decodeJSON[TreeResponse](rep.body)
	if err == nil && tree.SHA == "" {
		return TreeResponse{}, &APIError{StatusCode: http.StatusBadGateway, Kind: ErrKindUnavailable}
	}
	return tree, err
}

func (c *Client) CreateRef(ctx context.Context, opts RequestOptions, owner, repo string, body CreateRefRequest) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/git/refs"
	_, err = c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path, body: raw})
	return err
}

func (c *Client) PutContent(ctx context.Context, opts RequestOptions, repo RepoRef, filePath string, body PutContentRequest) (PutContentResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return PutContentResponse{}, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/contents/" + escapeFilePath(filePath)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPut, path: path, body: raw})
	if err != nil {
		return PutContentResponse{}, err
	}
	return decodeJSON[PutContentResponse](rep.body)
}

func (c *Client) CreatePullRequest(ctx context.Context, opts RequestOptions, owner, repo string, body CreatePRRequest) (PullRequestResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return PullRequestResponse{}, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/pulls"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path, body: raw})
	if err != nil {
		return PullRequestResponse{}, err
	}
	return decodeJSON[PullRequestResponse](rep.body)
}

func (c *Client) ListPullRequests(ctx context.Context, opts RequestOptions, owner, repo, head string) ([]PullRequestResponse, error) {
	q := url.Values{"state": []string{"all"}, "head": []string{head}}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/pulls"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: q})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]PullRequestResponse](rep.body)
}

func (c *Client) CreateWebhook(ctx context.Context, opts RequestOptions, owner, repo string, body WebhookRequest) (WebhookResponse, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return WebhookResponse{}, &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/hooks"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path, body: raw})
	if err != nil {
		return WebhookResponse{}, err
	}
	return decodeJSON[WebhookResponse](rep.body)
}

func (c *Client) UpdateWebhook(ctx context.Context, opts RequestOptions, repo RepoRef, hookID string, body WebhookRequest) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/hooks/" + url.PathEscape(hookID)
	_, err = c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPatch, path: path, body: raw})
	return err
}

func (c *Client) DeleteWebhook(ctx context.Context, opts RequestOptions, owner, repo, hookID string) error {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/hooks/" + url.PathEscape(hookID)
	_, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodDelete, path: path})
	return err
}

func (c *Client) GetWorkflow(ctx context.Context, opts RequestOptions, owner, repo, workflow string) (WorkflowResponse, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/actions/workflows/" + url.PathEscape(workflow)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return WorkflowResponse{}, err
	}
	return decodeJSON[WorkflowResponse](rep.body)
}

func (c *Client) DispatchWorkflow(ctx context.Context, opts RequestOptions, repo RepoRef, workflow string, body WorkflowDispatchRequest) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return &APIError{StatusCode: http.StatusBadRequest, Kind: ErrKindInvalid}
	}
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/workflows/" + url.PathEscape(workflow) + "/dispatches"
	_, err = c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path, body: raw})
	return err
}

func (c *Client) ListWorkflowRuns(ctx context.Context, opts RequestOptions, owner, repo, branch string) (WorkflowRunsResponse, error) {
	q := pageQuery(1, 20)
	if branch != "" {
		q.Set("branch", branch)
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/actions/runs"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: q})
	if err != nil {
		return WorkflowRunsResponse{}, err
	}
	return decodeJSON[WorkflowRunsResponse](rep.body)
}

func (c *Client) GetWorkflowRun(ctx context.Context, opts RequestOptions, owner, repo, runID string) (WorkflowRun, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/actions/runs/" + url.PathEscape(runID)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path})
	if err != nil {
		return WorkflowRun{}, err
	}
	return decodeJSON[WorkflowRun](rep.body)
}

func (c *Client) ListWorkflows(ctx context.Context, opts RequestOptions, repo RepoRef, pg PageOptions) (WorkflowsResponse, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/workflows"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: pageQuery(pg.Page, pg.PerPage)})
	if err != nil {
		return WorkflowsResponse{}, err
	}
	return decodeJSON[WorkflowsResponse](rep.body)
}

func workflowRunsQueryParams(q WorkflowRunsQuery) url.Values {
	vals := pageQuery(q.Page.Page, q.Page.PerPage)
	for _, kv := range []struct{ k, v string }{
		{"branch", q.Branch}, {"status", q.Status}, {"event", q.Event}, {"head_sha", q.HeadSHA},
	} {
		if kv.v != "" {
			vals.Set(kv.k, kv.v)
		}
	}
	return vals
}

func (c *Client) ListWorkflowRunsFiltered(ctx context.Context, opts RequestOptions, repo RepoRef, q WorkflowRunsQuery) (WorkflowRunsResponse, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs"
	if q.WorkflowID != "" {
		path = "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/workflows/" + url.PathEscape(q.WorkflowID) + "/runs"
	}
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: workflowRunsQueryParams(q)})
	if err != nil {
		return WorkflowRunsResponse{}, err
	}
	return decodeJSON[WorkflowRunsResponse](rep.body)
}

func (c *Client) ListWorkflowRunJobs(ctx context.Context, opts RequestOptions, repo RepoRef, runID string, pg PageOptions) (WorkflowJobsResponse, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs/" + url.PathEscape(runID) + "/jobs"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: pageQuery(pg.Page, pg.PerPage)})
	if err != nil {
		return WorkflowJobsResponse{}, err
	}
	return decodeJSON[WorkflowJobsResponse](rep.body)
}

func (c *Client) ListWorkflowRunArtifacts(ctx context.Context, opts RequestOptions, repo RepoRef, runID string, pg PageOptions) (WorkflowArtifactsResponse, error) {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs/" + url.PathEscape(runID) + "/artifacts"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: pageQuery(pg.Page, pg.PerPage)})
	if err != nil {
		return WorkflowArtifactsResponse{}, err
	}
	return decodeJSON[WorkflowArtifactsResponse](rep.body)
}

func (c *Client) GetRepoContent(ctx context.Context, opts RequestOptions, repo RepoRef, filePath, ref string) (RepoContentResponse, error) {
	q := url.Values{}
	if ref != "" {
		q.Set("ref", ref)
	}
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/contents/" + escapeFilePath(filePath)
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: q})
	if err != nil {
		return RepoContentResponse{}, err
	}
	return decodeJSON[RepoContentResponse](rep.body)
}

func (c *Client) RerunWorkflow(ctx context.Context, opts RequestOptions, repo RepoRef, runID string) error {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs/" + url.PathEscape(runID) + "/rerun"
	_, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path})
	return err
}

func (c *Client) RerunFailedJobs(ctx context.Context, opts RequestOptions, repo RepoRef, runID string) error {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs/" + url.PathEscape(runID) + "/rerun-failed-jobs"
	_, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path})
	return err
}

func (c *Client) CancelWorkflowRun(ctx context.Context, opts RequestOptions, repo RepoRef, runID string) error {
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/actions/runs/" + url.PathEscape(runID) + "/cancel"
	_, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodPost, path: path})
	return err
}
