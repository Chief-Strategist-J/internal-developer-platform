/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITHUB PROVIDER ADAPTER (V.3 role 11, I-56, I-146, I-147, I-157)

 1. Role:
    - Implements ports.GitProvider and ports.GitExplorer over src/infra/clients/github.
 2. Invariants:
    - Mints RS256 GitHub App JWTs and caches short-lived installation tokens safely; never logs or returns raw credentials.
    - Maps github.APIError kinds into typed contracts domain errors without leaking provider response text.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/observability/instrument"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/github"
)

const (
	credKeyAppID      = "app_id"
	credKeyInstallID  = "installation_id"
	credKeyPrivateKey = "private_key"
	ghRunPathPrefix   = "/actions/runs/"
)

type cachedInstallToken struct {
	token   string
	expires time.Time
}

type GitHubAdapter struct {
	gh     *github.Client
	cfg    contracts.Config
	mu     sync.Mutex
	tokens map[string]cachedInstallToken
}

func NewGitHubAdapter(cfg contracts.Config, gh *github.Client) *GitHubAdapter {
	if gh == nil {
		gh = github.NewClient(githubConfig(cfg))
	}
	return &GitHubAdapter{gh: gh, cfg: cfg, tokens: map[string]cachedInstallToken{}}
}

func githubConfig(cfg contracts.Config) github.Config {
	return github.Config{
		Timeout:               contracts.Seconds(max(cfg.CommitTimeoutSeconds, 1)),
		MaxResponseBytes:      cfg.MaxResponseBytes,
		MaxDiffBytes:          cfg.MaxDiffBytes,
		RequestsPerSecond:     cfg.RequestsPerSecond,
		AllowInsecureLoopback: cfg.AllowInsecureLoopback,
		RetryMaxAttempts:      cfg.RetryMaxAttempts,
		RetryBaseBackoff:      contracts.Millis(max(cfg.RetryBaseBackoffMillis, 1)),
		RetryMaxBackoff:       contracts.Seconds(max(cfg.RetryMaxBackoffSeconds, 1)),
		MaxRetryAfter:         contracts.Seconds(max(cfg.MaxRetryAfterSeconds, 1)),
		LogDownload: github.LogDownloadConfig{
			MaxLogBytes:          cfg.MaxLogBytes,
			MaxArchiveBytes:      cfg.MaxLogArchiveBytes,
			MaxArchiveEntries:    cfg.MaxLogArchiveEntries,
			MaxUncompressedBytes: cfg.MaxLogUncompressedBytes,
			AllowedHosts:         cfg.LogDownloadAllowedHosts,
		},
	}
}

var ghErrorKindMap = map[string]error{
	github.ErrKindCredential:  contracts.ErrCredentialRejected,
	github.ErrKindThrottled:   contracts.ErrThrottled,
	github.ErrKindNotFound:    contracts.ErrNotFound,
	github.ErrKindConflict:    contracts.ErrStaleBase,
	github.ErrKindHostBlocked: contracts.ErrHostNotAllowed,
	github.ErrKindTooLarge:    contracts.ErrResponseTooLarge,
	github.ErrKindUnknown:     contracts.ErrOutcomeUnknown,
}

func mapGitHubError(err error) error {
	if err == nil {
		return nil
	}
	var origin *instrument.OriginError
	if errors.As(err, &origin) {
		return err
	}
	var apiErr *github.APIError
	if !errors.As(err, &apiErr) {
		return contracts.ErrProviderUnavailable
	}
	if apiErr.Kind == github.ErrKindInvalid {
		if apiErr.StatusCode == http.StatusUnprocessableEntity {
			return contracts.ErrWorkflowRule
		}
		return contracts.ErrInvalid
	}
	if mapped, ok := ghErrorKindMap[apiErr.Kind]; ok {
		return mapped
	}
	return contracts.ErrProviderUnavailable
}

func ghSpan(ctx context.Context, op string, call func(context.Context) error) error {
	return instrument.HelperSpan(ctx, contracts.SpanAdapterPrefix+op, func(ctx context.Context) error {
		err := call(ctx)
		if err == nil {
			return nil
		}
		mapped := mapGitHubError(err)
		return instrument.Originate(contracts.ErrorType(mapped), fmt.Errorf("%w: %w", mapped, err))
	})
}

func (g *GitHubAdapter) opts(ctx context.Context, t contracts.ProviderTarget) (github.RequestOptions, error) {
	tok, err := g.resolveToken(ctx, t)
	if err != nil {
		return github.RequestOptions{}, err
	}
	return github.RequestOptions{TenantID: t.TenantID, BaseURL: t.BaseURL, AllowedHosts: t.Hosts, Token: tok, CAPEM: t.CAPEM.Reveal()}, nil
}

func (g *GitHubAdapter) resolveToken(ctx context.Context, t contracts.ProviderTarget) (string, error) {
	if t.AuthScheme != contracts.AuthApp {
		return token(t), nil
	}
	appID := t.Credentials[credKeyAppID].Reveal()
	installID := t.Credentials[credKeyInstallID].Reveal()
	pem := t.Credentials[credKeyPrivateKey].Reveal()
	cacheKey := t.ConnectionID + ":" + installID
	if cached, ok := g.cachedToken(cacheKey); ok {
		return cached, nil
	}
	appJWT, err := github.MintAppJWT(appID, pem, time.Now().UTC())
	if err != nil {
		return "", mapGitHubError(err)
	}
	var res github.InstallationTokenResponse
	err = ghSpan(ctx, "exchange_installation_token", func(ctx context.Context) (e error) {
		res, e = g.gh.ExchangeInstallationToken(ctx, github.RequestOptions{TenantID: t.TenantID, BaseURL: t.BaseURL, AllowedHosts: t.Hosts, CAPEM: t.CAPEM.Reveal()}, installID, appJWT)
		return e
	})
	if err != nil {
		return "", mapGitHubError(err)
	}
	g.storeToken(cacheKey, res)
	return res.Token, nil
}

func (g *GitHubAdapter) ResolveShortLivedToken(ctx context.Context, t contracts.ProviderTarget) (contracts.Credential, error) {
	tok, err := g.resolveToken(ctx, t)
	if err != nil {
		return contracts.Credential{}, err
	}
	return contracts.NewCredential(tok), nil
}

func (g *GitHubAdapter) cachedToken(key string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	item, ok := g.tokens[key]
	if ok && item.token != "" && item.expires.After(time.Now().UTC().Add(time.Minute)) {
		return item.token, true
	}
	return "", false
}

func (g *GitHubAdapter) storeToken(key string, res github.InstallationTokenResponse) {
	exp := res.ExpiresAt
	if exp.IsZero() {
		exp = time.Now().UTC().Add(50 * time.Minute)
	}
	g.mu.Lock()
	g.tokens[key] = cachedInstallToken{token: res.Token, expires: exp}
	g.mu.Unlock()
}

func (g *GitHubAdapter) Verify(ctx context.Context, t contracts.ProviderTarget) (contracts.Identity, error) {
	if t.AuthScheme == contracts.AuthApp {
		return g.verifyApp(ctx, t)
	}
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.Identity{}, err
	}
	var id github.IdentityResult
	err = ghSpan(ctx, "verify_identity", func(ctx context.Context) (e error) {
		id, e = g.gh.VerifyIdentity(ctx, opts)
		return e
	})
	if err != nil {
		return contracts.Identity{}, mapGitHubError(err)
	}
	return contracts.Identity{Login: id.Login, Scopes: id.Scopes}, nil
}

func (g *GitHubAdapter) verifyApp(ctx context.Context, t contracts.ProviderTarget) (contracts.Identity, error) {
	if _, err := g.resolveToken(ctx, t); err != nil {
		return contracts.Identity{}, err
	}
	return contracts.Identity{
		Login:        "github-app:" + t.Credentials[credKeyAppID].Reveal(),
		Capabilities: []string{contracts.PurposeRead, contracts.PurposeWriteBranch, contracts.PurposeOpenPR, contracts.PurposeWebhook, contracts.PurposeCITrigger},
	}, nil
}

func (g *GitHubAdapter) RepositoryAccess(ctx context.Context, t contracts.ProviderTarget, owner, name string) (contracts.RepoInfo, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.RepoInfo{}, err
	}
	var repo github.Repository
	err = ghSpan(ctx, "get_repository", func(ctx context.Context) (e error) {
		repo, e = g.gh.GetRepository(ctx, opts, owner, name)
		return e
	})
	if err != nil {
		mapped := mapGitHubError(err)
		if errors.Is(mapped, contracts.ErrNotFound) {
			return contracts.RepoInfo{}, contracts.ErrRepoNotAccessible
		}
		return contracts.RepoInfo{}, mapped
	}
	caps := permissionCaps(repo.Permissions.Pull, repo.Permissions.Push, repo.Permissions.Admin)
	return contracts.RepoInfo{DefaultBranch: repo.DefaultBranch, Capabilities: caps}, nil
}

func (g *GitHubAdapter) LookupChange(ctx context.Context, t contracts.ProviderTarget, req contracts.ChangeRequest) (contracts.ChangeResult, bool, error) {
	if req.Direct {
		return contracts.ChangeResult{}, false, nil
	}
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.ChangeResult{}, false, err
	}
	var prs []github.PullRequestResponse
	err = ghSpan(ctx, "list_pull_requests", func(ctx context.Context) (e error) {
		prs, e = g.gh.ListPullRequests(ctx, opts, req.Owner, req.Repo, req.Owner+":"+req.Branch)
		return e
	})
	if err != nil {
		return contracts.ChangeResult{}, false, mapGitHubError(err)
	}
	if len(prs) == 0 {
		return contracts.ChangeResult{}, false, nil
	}
	return contracts.ChangeResult{Branch: prs[0].Head.Ref, CommitSHA: prs[0].Head.SHA, URL: prs[0].HTMLURL, Existing: true}, true, nil
}

func (g *GitHubAdapter) CommitChange(ctx context.Context, t contracts.ProviderTarget, req contracts.ChangeRequest) (contracts.ChangeResult, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.ChangeResult{}, err
	}
	if !req.Direct {
		if err := g.createBranch(ctx, opts, req); err != nil {
			return contracts.ChangeResult{}, err
		}
	}
	var put github.PutContentResponse
	err = ghSpan(ctx, "put_content", func(ctx context.Context) (e error) {
		put, e = g.gh.PutContent(ctx, opts, github.RepoRef{Owner: req.Owner, Name: req.Repo}, req.Path, github.PutContentRequest{
			Message: req.Message, Content: base64.StdEncoding.EncodeToString([]byte(req.Content)), Branch: req.Branch,
		})
		return e
	})
	if err != nil {
		return contracts.ChangeResult{}, mapGitHubError(err)
	}
	return g.finishChange(ctx, opts, req, put)
}

func (g *GitHubAdapter) createBranch(ctx context.Context, opts github.RequestOptions, req contracts.ChangeRequest) error {
	var ref github.RefResponse
	var err error
	err = ghSpan(ctx, "get_ref", func(ctx context.Context) (e error) {
		ref, e = g.gh.GetRef(ctx, opts, req.Owner, req.Repo, req.BaseBranch)
		return e
	})
	if err != nil {
		return mapGitHubError(err)
	}
	err = ghSpan(ctx, "create_ref", func(ctx context.Context) error {
		return g.gh.CreateRef(ctx, opts, req.Owner, req.Repo, github.CreateRefRequest{Ref: "refs/heads/" + req.Branch, SHA: ref.Object.SHA})
	})
	if mapped := mapGitHubError(err); mapped != nil && !errors.Is(mapped, contracts.ErrStaleBase) {
		return mapped
	}
	return nil
}

func (g *GitHubAdapter) finishChange(ctx context.Context, opts github.RequestOptions, req contracts.ChangeRequest, put github.PutContentResponse) (contracts.ChangeResult, error) {
	if req.Direct {
		return contracts.ChangeResult{Branch: req.Branch, CommitSHA: put.Commit.SHA, URL: put.Commit.HTMLURL, Direct: true}, nil
	}
	var pr github.PullRequestResponse
	var err error
	err = ghSpan(ctx, "create_pull_request", func(ctx context.Context) (e error) {
		pr, e = g.gh.CreatePullRequest(ctx, opts, req.Owner, req.Repo, github.CreatePRRequest{Title: req.Title, Head: req.Branch, Base: req.BaseBranch})
		return e
	})
	if err != nil {
		return contracts.ChangeResult{}, mapGitHubError(err)
	}
	return contracts.ChangeResult{Branch: req.Branch, CommitSHA: put.Commit.SHA, URL: pr.HTMLURL}, nil
}

func (g *GitHubAdapter) CreateWebhook(ctx context.Context, t contracts.ProviderTarget, hook contracts.HookSpec) (string, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return "", err
	}
	events := hook.Events
	if len(events) == 0 {
		events = []string{"push", "pull_request", "workflow_run"}
	}
	var res github.WebhookResponse
	err = ghSpan(ctx, "create_webhook", func(ctx context.Context) (e error) {
		res, e = g.gh.CreateWebhook(ctx, opts, hook.Owner, hook.Repo, github.WebhookRequest{
			Name: "web", Active: true, Events: events,
			Config: github.WebhookConfig{URL: hook.URL, ContentType: "json", Secret: hook.Secret.Reveal()},
		})
		return e
	})
	if err != nil {
		return "", mapGitHubError(err)
	}
	return strconv.FormatInt(res.ID, 10), nil
}

func (g *GitHubAdapter) UpdateWebhook(ctx context.Context, t contracts.ProviderTarget, hook contracts.HookSpec) error {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return err
	}
	return mapGitHubError(ghSpan(ctx, "update_webhook", func(ctx context.Context) error {
		return g.gh.UpdateWebhook(ctx, opts, github.RepoRef{Owner: hook.Owner, Name: hook.Repo}, hook.HookID, github.WebhookRequest{
			Active: true, Config: github.WebhookConfig{URL: hook.URL, ContentType: "json", Secret: hook.Secret.Reveal()},
		})
	}))
}

func (g *GitHubAdapter) DeleteWebhook(ctx context.Context, t contracts.ProviderTarget, hook contracts.HookSpec) error {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return err
	}
	err = mapGitHubError(ghSpan(ctx, "delete_webhook", func(ctx context.Context) error {
		return g.gh.DeleteWebhook(ctx, opts, hook.Owner, hook.Repo, hook.HookID)
	}))
	if errors.Is(err, contracts.ErrNotFound) {
		return nil
	}
	return err
}

func (g *GitHubAdapter) PipelineExists(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest) (bool, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return false, err
	}
	err = ghSpan(ctx, "get_workflow", func(ctx context.Context) (e error) {
		_, e = g.gh.GetWorkflow(ctx, opts, req.Owner, req.Repo, req.Pipeline)
		return e
	})
	if mapped := mapGitHubError(err); mapped != nil {
		if errors.Is(mapped, contracts.ErrNotFound) {
			return false, nil
		}
		return false, mapped
	}
	return true, nil
}

func (g *GitHubAdapter) TriggerPipeline(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest) (contracts.RunResult, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.RunResult{}, err
	}
	err = ghSpan(ctx, "dispatch_workflow", func(ctx context.Context) error {
		return g.gh.DispatchWorkflow(ctx, opts, github.RepoRef{Owner: req.Owner, Name: req.Repo}, req.Pipeline, github.WorkflowDispatchRequest{Ref: req.Ref})
	})
	if err != nil {
		return contracts.RunResult{}, mapGitHubError(err)
	}
	return contracts.RunResult{State: contracts.RunQueued}, nil
}

func (g *GitHubAdapter) LookupRun(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest) (contracts.RunResult, bool, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.RunResult{}, false, err
	}
	var runs github.WorkflowRunsResponse
	err = ghSpan(ctx, "list_workflow_runs", func(ctx context.Context) (e error) {
		runs, e = g.gh.ListWorkflowRuns(ctx, opts, req.Owner, req.Repo, req.Ref)
		return e
	})
	if err != nil {
		return contracts.RunResult{}, false, mapGitHubError(err)
	}
	for _, r := range runs.WorkflowRuns {
		if strings.EqualFold(r.HeadSHA, req.SHA) {
			return toRunResult(r), true, nil
		}
	}
	return contracts.RunResult{}, false, nil
}

func (g *GitHubAdapter) PipelineStatus(ctx context.Context, t contracts.ProviderTarget, req contracts.TriggerRequest, runID string) (contracts.RunResult, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.RunResult{}, err
	}
	if runID == "" {
		res, ok, lerr := g.LookupRun(ctx, t, req)
		if lerr != nil || !ok {
			return contracts.RunResult{State: contracts.RunQueued}, lerr
		}
		return res, nil
	}
	var run github.WorkflowRun
	err = ghSpan(ctx, "get_workflow_run", func(ctx context.Context) (e error) {
		run, e = g.gh.GetWorkflowRun(ctx, opts, req.Owner, req.Repo, runID)
		return e
	})
	if err != nil {
		return contracts.RunResult{}, mapGitHubError(err)
	}
	return toRunResult(run), nil
}

func toRunResult(r github.WorkflowRun) contracts.RunResult {
	raw := r.Status
	if r.Conclusion != "" {
		raw = r.Conclusion
	}
	return contracts.RunResult{ProviderRunID: strconv.FormatInt(r.ID, 10), URL: r.HTMLURL, State: normalizeState(raw)}
}

func (g *GitHubAdapter) ListOrganizations(ctx context.Context, t contracts.ProviderTarget) ([]contracts.Organization, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var orgs []github.Organization
	err = ghSpan(ctx, "list_organizations", func(ctx context.Context) (e error) {
		orgs, e = g.gh.ListOrganizations(ctx, opts)
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.Organization, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, contracts.Organization{Login: o.Login, ID: strconv.FormatInt(o.ID, 10), Description: o.Description, AvatarURL: o.AvatarURL})
	}
	return out, nil
}

func (g *GitHubAdapter) ListRemoteRepositories(ctx context.Context, t contracts.ProviderTarget, org string, page contracts.ExplorerPage) ([]contracts.RemoteRepository, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var repos []github.Repository
	if t.AuthScheme == contracts.AuthApp && org == "" {
		err = ghSpan(ctx, "list_installation_repositories", func(ctx context.Context) (e error) {
			repos, e = g.gh.ListInstallationRepositories(ctx, opts, page.Page, page.PerPage)
			return e
		})
	} else {
		err = ghSpan(ctx, "list_org_repositories", func(ctx context.Context) (e error) {
			repos, e = g.gh.ListOrgRepositories(ctx, opts, org, page.Page, page.PerPage)
			return e
		})
	}
	if err != nil {
		return nil, mapGitHubError(err)
	}
	return mapRemoteRepos(repos), nil
}

func mapRemoteRepos(repos []github.Repository) []contracts.RemoteRepository {
	out := make([]contracts.RemoteRepository, 0, len(repos))
	for _, r := range repos {
		out = append(out, contracts.RemoteRepository{Owner: r.Owner.Login, Name: r.Name, FullName: r.FullName, DefaultBranch: r.DefaultBranch, Private: r.Private, HTMLURL: r.HTMLURL, Capabilities: permissionCaps(r.Permissions.Pull, r.Permissions.Push, r.Permissions.Admin)})
	}
	return out
}

func (g *GitHubAdapter) ListBranches(ctx context.Context, t contracts.ProviderTarget, owner, name string, page contracts.ExplorerPage) ([]contracts.BranchDetail, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var branches []github.Branch
	err = ghSpan(ctx, "list_branches", func(ctx context.Context) (e error) {
		branches, e = g.gh.ListBranches(ctx, opts, github.RepoRef{Owner: owner, Name: name}, github.PageOptions{Page: page.Page, PerPage: page.PerPage})
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	out := make([]contracts.BranchDetail, 0, len(branches))
	for _, b := range branches {
		out = append(out, contracts.BranchDetail{Name: b.Name, CommitSHA: b.Commit.SHA, Protected: b.Protected})
	}
	return out, nil
}

func (g *GitHubAdapter) GetBranch(ctx context.Context, t contracts.ProviderTarget, owner, name, branch string) (contracts.BranchDetail, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.BranchDetail{}, err
	}
	var b github.Branch
	err = ghSpan(ctx, "get_branch", func(ctx context.Context) (e error) {
		b, e = g.gh.GetBranch(ctx, opts, owner, name, branch)
		return e
	})
	if err != nil {
		return contracts.BranchDetail{}, mapGitHubError(err)
	}
	return contracts.BranchDetail{Name: b.Name, CommitSHA: b.Commit.SHA, Protected: b.Protected}, nil
}

func (g *GitHubAdapter) ListCommits(ctx context.Context, t contracts.ProviderTarget, owner, name, branch string) ([]contracts.CommitSummary, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return nil, err
	}
	var items []github.CommitItem
	err = ghSpan(ctx, "list_commits", func(ctx context.Context) (e error) {
		items, e = g.gh.ListCommits(ctx, opts, owner, name, branch)
		return e
	})
	if err != nil {
		return nil, mapGitHubError(err)
	}
	return mapCommits(items), nil
}

func mapCommits(items []github.CommitItem) []contracts.CommitSummary {
	out := make([]contracts.CommitSummary, 0, len(items))
	for _, c := range items {
		out = append(out, contracts.CommitSummary{SHA: c.SHA, Message: c.Commit.Message, AuthorName: c.Commit.Author.Name, AuthoredAt: c.Commit.Author.Date, HTMLURL: c.HTMLURL})
	}
	return out
}

func (g *GitHubAdapter) CompareRefs(ctx context.Context, t contracts.ProviderTarget, q contracts.CompareQuery, owner, name string) (contracts.CompareResult, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.CompareResult{}, err
	}
	basehead := q.Base + "..." + q.Head
	var cmp github.CompareResponse
	err = ghSpan(ctx, "compare_refs", func(ctx context.Context) (e error) {
		cmp, e = g.gh.CompareRefs(ctx, opts, owner, name, basehead)
		return e
	})
	if err != nil {
		return contracts.CompareResult{}, mapGitHubError(err)
	}
	return contracts.CompareResult{
		Status: cmp.Status, AheadBy: cmp.AheadBy, BehindBy: cmp.BehindBy,
		TotalCommits: cmp.TotalCommits, HTMLURL: cmp.HTMLURL, Commits: mapCommits(cmp.Commits),
	}, nil
}

func (g *GitHubAdapter) GetBranchProtection(ctx context.Context, t contracts.ProviderTarget, owner, name, branch string) (contracts.BranchProtection, error) {
	opts, err := g.opts(ctx, t)
	if err != nil {
		return contracts.BranchProtection{}, err
	}
	var bp github.BranchProtectionResponse
	err = ghSpan(ctx, "get_branch_protection", func(ctx context.Context) (e error) {
		bp, e = g.gh.GetBranchProtection(ctx, opts, owner, name, branch)
		return e
	})
	if err != nil {
		mapped := mapGitHubError(err)
		if errors.Is(mapped, contracts.ErrNotFound) {
			return contracts.BranchProtection{Branch: branch}, nil
		}
		return contracts.BranchProtection{}, mapped
	}
	return contracts.BranchProtection{
		Branch: branch, EnforceAdmins: bp.EnforceAdmins.Enabled,
		RequiredApprovals:      bp.RequiredPullRequestReviews.RequiredApprovingReviewCount,
		RequireCodeOwnerReview: bp.RequiredPullRequestReviews.RequireCodeOwnerReviews,
		RequiredStatusChecks:   bp.RequiredStatusChecks.Contexts,
		AllowForcePushes:       bp.AllowForcePushes.Enabled, AllowDeletions: bp.AllowDeletions.Enabled,
	}, nil
}

func (g *GitHubAdapter) ExchangeOAuth(ctx context.Context, cmd contracts.ExchangeOAuthCommand) (string, contracts.Identity, error) {
	if g.cfg.OAuthClientID == "" || g.cfg.OAuthClientSecret == "" {
		return "", contracts.Identity{}, contracts.ErrUnsupportedAuth
	}
	base := cmd.BaseURL
	if base == "" {
		base = "https://github.com"
	}
	hosts := rules.AllowedHostsFor(contracts.ProviderSpec{CloudHosts: []string{"github.com", "api.github.com"}}, g.cfg.HostsFor(cmd.TenantID))
	var res github.OAuthTokenResponse
	var err error
	err = ghSpan(ctx, "exchange_oauth_code", func(ctx context.Context) (e error) {
		res, e = g.gh.ExchangeOAuthCode(ctx, github.RequestOptions{TenantID: cmd.TenantID, BaseURL: base, AllowedHosts: hosts}, github.OAuthTokenRequest{
			ClientID: g.cfg.OAuthClientID, ClientSecret: g.cfg.OAuthClientSecret, Code: cmd.Code, RedirectURI: cmd.RedirectURI,
		})
		return e
	})
	if err != nil {
		return "", contracts.Identity{}, mapGitHubError(err)
	}
	var id github.IdentityResult
	err = ghSpan(ctx, "verify_identity", func(ctx context.Context) (e error) {
		id, e = g.gh.VerifyIdentity(ctx, github.RequestOptions{TenantID: cmd.TenantID, BaseURL: cmd.BaseURL, AllowedHosts: hosts, Token: res.AccessToken})
		return e
	})
	if err != nil {
		return "", contracts.Identity{}, mapGitHubError(err)
	}
	return res.AccessToken, contracts.Identity{Login: id.Login, Scopes: id.Scopes}, nil
}
