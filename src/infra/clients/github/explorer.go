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
	q := pageQuery(1, 50)
	if branch != "" {
		q.Set("sha", branch)
	}
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/commits"
	rep, err := c.doRaw(ctx, rawCall{opts: opts, method: http.MethodGet, path: path, query: q})
	if err != nil {
		return nil, err
	}
	return decodeJSON[[]CommitItem](rep.body)
}

func (c *Client) CompareRefs(ctx context.Context, opts RequestOptions, owner, repo, basehead string) (CompareResponse, error) {
	path := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/compare/" + basehead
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
	path := "/repos/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + "/contents/" + filePath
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
