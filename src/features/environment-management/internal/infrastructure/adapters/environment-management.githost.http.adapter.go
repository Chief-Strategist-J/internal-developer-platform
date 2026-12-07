/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SWAPPABLE GIT HOST HTTP ADAPTERS (GitHub v3 + GitLab v4)

 1. Role:
    - Implements ports.GitHostPort using GitHub REST API v3 (default) or self-hosted/open-source GitLab CE/EE REST v4
      selected via config.git_provider.
 2. Invariants:
    - Fail-closed with HTTP 503 when base URL or owner/repo/project coordinates are unset.
    - Uses shared ControlPlaneHTTPAdapter bounded transport + resilience executor (I-146/I-147).
    - Zero inline comments below this header; <= 30 lines per function; <= 5 parameters.
*/
package adapters

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/constants"
	"internal-developer-platform/src/shared/errors"
)

type GitHubGitHostAdapter struct {
	cp         *ControlPlaneHTTPAdapter
	baseURL    string
	owner      string
	repo       string
	baseBranch string
}

type GitLabGitHostAdapter struct {
	cp         *ControlPlaneHTTPAdapter
	baseURL    string
	projectID  string
	baseBranch string
}

func resolveGitHostToken(cfg ControlPlaneHTTPConfig) string {
	if tok := strings.TrimSpace(cfg.GitHostToken); tok != "" {
		return tok
	}
	return strings.TrimSpace(cfg.BearerToken)
}

type githubAppInstallTokenResp struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (g *GitHubGitHostAdapter) resolveGitHubToken(ctx context.Context) (string, error) {
	cfg := g.cp.cfg
	if strings.TrimSpace(cfg.GitHubAppID) == "" || strings.TrimSpace(cfg.GitHubAppInstallationID) == "" || strings.TrimSpace(cfg.GitHubAppPrivateKeyPEM) == "" {
		return resolveGitHostToken(cfg), nil
	}
	g.cp.gitTokenMu.Lock()
	defer g.cp.gitTokenMu.Unlock()
	if g.cp.cachedGitToken != "" && g.cp.cachedGitExpiry.After(time.Now().UTC().Add(time.Minute)) {
		return g.cp.cachedGitToken, nil
	}
	jwtTok, err := mintGitHubAppJWT(cfg.GitHubAppID, cfg.GitHubAppPrivateKeyPEM)
	if err != nil {
		return "", err
	}
	return g.exchangeInstallationToken(ctx, cfg.GitHubAppInstallationID, jwtTok)
}

func mintGitHubAppJWT(appID, rawPEM string) (string, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(rawPEM), `\n`, "\n")
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(normalized))
	if err != nil {
		return "", errors.NewInternalError("github app private key parse failed: " + err.Error())
	}
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Issuer:    strings.TrimSpace(appID),
		IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
		ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		return "", errors.NewInternalError("github app jwt signing failed: " + err.Error())
	}
	return tok, nil
}

func (g *GitHubGitHostAdapter) exchangeInstallationToken(ctx context.Context, installationID, jwtTok string) (string, error) {
	tokPath, err := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitHubAppInstallToken, url.PathEscape(strings.TrimSpace(installationID)))
	if err != nil {
		return "", err
	}
	var resp githubAppInstallTokenResp
	hdrs := map[string]string{"Accept": "application/vnd.github+json"}
	if err := callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[struct{}, githubAppInstallTokenResp]{
		integrationID: gitHostIntegrationID, op: "github_app_install_token", method: http.MethodPost,
		fullURL: tokPath, reqBody: &struct{}{}, dest: &resp, tokenOverride: jwtTok, headers: hdrs,
	}); err != nil {
		return "", err
	}
	if strings.TrimSpace(resp.Token) == "" {
		return "", errors.NewDownstreamUnavailableError("github app returned empty installation token")
	}
	exp := resp.ExpiresAt
	if exp.IsZero() {
		exp = time.Now().UTC().Add(50 * time.Minute)
	}
	g.cp.cachedGitToken, g.cp.cachedGitExpiry = resp.Token, exp
	return resp.Token, nil
}

func NewGitHostAdapter(cfg ControlPlaneHTTPConfig, cp *ControlPlaneHTTPAdapter) ports.GitHostPort {
	base := strings.TrimSpace(cfg.GitHubBaseBranch)
	if base == "" {
		base = "main"
	}
	if strings.EqualFold(strings.TrimSpace(cfg.GitProvider), "gitlab") {
		return &GitLabGitHostAdapter{
			cp: cp, baseURL: cfg.GitHostBaseURL, projectID: cfg.GitLabProjectID, baseBranch: base,
		}
	}
	return &GitHubGitHostAdapter{
		cp: cp, baseURL: cfg.GitHostBaseURL, owner: cfg.GitHubOwner, repo: cfg.GitHubRepo, baseBranch: base,
	}
}

type githubRefResp struct {
	Object struct {
		SHA string `json:"sha"`
	} `json:"object"`
}

type githubCreateRefReq struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
}

type githubPutContentReq struct {
	Message string `json:"message"`
	Content string `json:"content"`
	Branch  string `json:"branch"`
}

type githubCreatePRReq struct {
	Title string `json:"title"`
	Head  string `json:"head"`
	Base  string `json:"base"`
}

type githubPRResp struct {
	HTMLURL string `json:"html_url"`
}

type gitBranchCommitSpec struct {
	repoPrefix   string
	stackName    string
	branchName   string
	renderedJSON string
	baseSHA      string
	token        string
}

func (g *GitHubGitHostAdapter) CommitAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error) {
	if g.cp.disabled.Load() {
		return "", errors.NewDownstreamUnavailableError(gitHostIntegrationID + " disabled by kill switch")
	}
	if strings.TrimSpace(g.owner) == "" || strings.TrimSpace(g.repo) == "" {
		return "", errors.NewDownstreamUnavailableError("github owner/repo not configured: fail-closed")
	}
	tok, tErr := g.resolveGitHubToken(ctx)
	if tErr != nil {
		return "", tErr
	}
	var ref githubRefResp
	getRefPath, pErr := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitHubGetRef, g.owner, g.repo, g.baseBranch)
	if pErr != nil {
		return "", pErr
	}
	if err := callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[struct{}, githubRefResp]{
		integrationID: gitHostIntegrationID, op: "github_get_ref", method: http.MethodGet,
		fullURL: getRefPath, dest: &ref, tokenOverride: tok,
	}); err != nil {
		return "", err
	}
	return g.createBranchFileAndPR(ctx, gitBranchCommitSpec{
		stackName: stackName, branchName: branchName,
		renderedJSON: renderedJSON, baseSHA: ref.Object.SHA, token: tok,
	})
}

func (g *GitHubGitHostAdapter) createBranchFileAndPR(ctx context.Context, spec gitBranchCommitSpec) (string, error) {
	createRefPath, err := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitHubCreateRef, g.owner, g.repo)
	if err != nil {
		return "", err
	}
	if err := callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[githubCreateRefReq, struct{}]{
		integrationID: gitHostIntegrationID, op: "github_create_ref", method: http.MethodPost,
		fullURL: createRefPath, reqBody: &githubCreateRefReq{Ref: "refs/heads/" + spec.branchName, SHA: spec.baseSHA},
		tokenOverride: spec.token,
	}); err != nil {
		return "", err
	}
	return g.putContentAndOpenPR(ctx, spec)
}

func (g *GitHubGitHostAdapter) putContentAndOpenPR(ctx context.Context, spec gitBranchCommitSpec) (string, error) {
	putPath, err := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitHubPutContents, g.owner, g.repo, spec.stackName)
	if err != nil {
		return "", err
	}
	putReq := githubPutContentReq{
		Message: "env: update " + spec.stackName,
		Content: base64.StdEncoding.EncodeToString([]byte(spec.renderedJSON)),
		Branch:  spec.branchName,
	}
	if err := callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[githubPutContentReq, struct{}]{
		integrationID: gitHostIntegrationID, op: "github_put_contents", method: http.MethodPut,
		fullURL: putPath, reqBody: &putReq, tokenOverride: spec.token,
	}); err != nil {
		return "", err
	}
	return g.openGitHubPullRequest(ctx, spec)
}

func (g *GitHubGitHostAdapter) openGitHubPullRequest(ctx context.Context, spec gitBranchCommitSpec) (string, error) {
	pullPath, err := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitHubCreatePull, g.owner, g.repo)
	if err != nil {
		return "", err
	}
	var pr githubPRResp
	prReq := githubCreatePRReq{Title: "env: provision " + spec.stackName, Head: spec.branchName, Base: g.baseBranch}
	err = callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[githubCreatePRReq, githubPRResp]{
		integrationID: gitHostIntegrationID, op: "github_create_pull", method: http.MethodPost,
		fullURL: pullPath, reqBody: &prReq, dest: &pr, tokenOverride: spec.token,
	})
	return pr.HTMLURL, err
}

type gitlabCommitAction struct {
	Action   string `json:"action"`
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
}

type gitlabCommitReq struct {
	Branch        string               `json:"branch"`
	StartBranch   string               `json:"start_branch"`
	CommitMessage string               `json:"commit_message"`
	Actions       []gitlabCommitAction `json:"actions"`
}

type gitlabMRReq struct {
	SourceBranch string `json:"source_branch"`
	TargetBranch string `json:"target_branch"`
	Title        string `json:"title"`
}

type gitlabMRResp struct {
	WebURL string `json:"web_url"`
}

func (g *GitLabGitHostAdapter) CommitAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error) {
	if strings.TrimSpace(g.projectID) == "" {
		return "", errors.NewDownstreamUnavailableError("gitlab_project_id not configured: fail-closed")
	}
	escapedProj := url.PathEscape(g.projectID)
	commitPath, err := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitLabCommit, escapedProj)
	if err != nil {
		return "", err
	}
	commitReq := gitlabCommitReq{
		Branch: branchName, StartBranch: g.baseBranch, CommitMessage: "env: update " + stackName,
		Actions: []gitlabCommitAction{{
			Action: "create", FilePath: "environments/" + stackName + "/main.tf.json", Content: renderedJSON,
		}},
	}
	if err := callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[gitlabCommitReq, struct{}]{
		integrationID: gitHostIntegrationID, op: "gitlab_commit", method: http.MethodPost,
		fullURL: commitPath, reqBody: &commitReq, tokenOverride: resolveGitHostToken(g.cp.cfg),
	}); err != nil {
		return "", err
	}
	return g.openGitLabMR(ctx, escapedProj, stackName, branchName)
}

func (g *GitLabGitHostAdapter) openGitLabMR(ctx context.Context, escapedProj, stackName, branchName string) (string, error) {
	mrPath, err := resolveConfiguredEndpoint(g.cp.cfg.Endpoints, constants.ExtEndpointKeyGitLabCreateMR, escapedProj)
	if err != nil {
		return "", err
	}
	var mr gitlabMRResp
	mrReq := gitlabMRReq{SourceBranch: branchName, TargetBranch: g.baseBranch, Title: "env: provision " + stackName}
	err = callControlPlaneTypedJSON(ctx, g.cp, g.baseURL, gcpTypedSpec[gitlabMRReq, gitlabMRResp]{
		integrationID: gitHostIntegrationID, op: "gitlab_create_mr", method: http.MethodPost,
		fullURL: mrPath, reqBody: &mrReq, dest: &mr, tokenOverride: resolveGitHostToken(g.cp.cfg),
	})
	return mr.WebURL, err
}
