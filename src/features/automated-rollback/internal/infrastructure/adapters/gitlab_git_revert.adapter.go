/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITLAB GIT REVERT ADAPTER (V.3 role 11, RB-04, OB v4.0)

1. Purpose:
   - Implements ports.GitRevertPort against the GitLab merge request API (selected by git_revert.provider).
2. Invariants:
   - Endpoint, token, project path, base branch and timeout come from config; redirects are blocked.
   - Zero inline comments below this header.
*/

package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const (
	gitlabProjectsPath   = "/api/v4/projects/"
	gitlabMergeRequests  = "/merge_requests"
	gitlabTokenHeader    = "PRIVATE-TOKEN"
	gitlabRevertBranchPf = "revert-"
)

type GitLabGitRevertAdapter struct {
	baseURL    string
	token      string
	repository string
	baseBranch string
	client     *http.Client
	executor   *resilience.ResilienceExecutor
}

func NewGitLabGitRevertAdapter(baseURL, token, repository, baseBranch string, timeout time.Duration) *GitLabGitRevertAdapter {
	return &GitLabGitRevertAdapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		repository: strings.Trim(repository, "/"),
		baseBranch: baseBranch,
		client:     resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: timeout, BlockRedirects: true}),
		executor:   newAdapterExecutor("automated-rollback-git-revert"),
	}
}

type gitlabMergeRequestResponse struct {
	WebURL string `json:"web_url"`
}

func (g *GitLabGitRevertAdapter) buildRequest(ctx context.Context, in contracts.TriggerRollbackInput) (*http.Request, error) {
	payload, mErr := json.Marshal(map[string]string{"title": "revert(" + in.ServiceName + "): " + in.AbortedSHA, "source_branch": gitlabRevertBranchPf + in.AbortedSHA, "target_branch": g.baseBranch})
	if mErr != nil {
		return nil, instrument.FromExternal(mErr)
	}
	endpoint := g.baseURL + gitlabProjectsPath + url.PathEscape(g.repository) + gitlabMergeRequests
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if reqErr != nil {
		return nil, instrument.FromExternal(reqErr)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	req.Header.Set(gitlabTokenHeader, g.token)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func (g *GitLabGitRevertAdapter) OpenSignedRevertPR(ctx context.Context, in contracts.TriggerRollbackInput) (string, error) {
	start := time.Now()
	mrURL, err := instrument.ClientSpanResult(ctx, "POST git_provider open_revert_pr", func(cctx context.Context) (string, error) {
		if uErr := validateOutboundURL(g.baseURL); uErr != nil {
			return "", uErr
		}
		var out string
		execErr := g.executor.Execute(cctx, false, func(execCtx context.Context) error {
			u, mErr := g.doOpenMR(execCtx, in)
			out = u
			return mErr
		})
		return out, execErr
	})
	return mrURL, recordCPMetric("automated-rollback-git-revert-bot", "open_revert_pr", start, err)
}

func (g *GitLabGitRevertAdapter) doOpenMR(ctx context.Context, in contracts.TriggerRollbackInput) (string, error) {
	req, reqErr := g.buildRequest(ctx, in)
	if reqErr != nil {
		return "", reqErr
	}
	resp, doErr := g.client.Do(req)
	if doErr != nil {
		return "", instrument.FromExternal(sharederrors.NewDownstreamUnavailableError("gitlab revert merge request API failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if kind := gitProviderErrorKind(resp.StatusCode); kind != "" {
		return "", instrument.NewError(kind, fmt.Sprintf("gitlab revert merge request API returned status %d", resp.StatusCode))
	}
	var parsed gitlabMergeRequestResponse
	if dErr := json.NewDecoder(io.LimitReader(resp.Body, maxControlPlaneBody)).Decode(&parsed); dErr != nil {
		return "", instrument.FromExternal(dErr)
	}
	if !strings.HasPrefix(parsed.WebURL, "https://") && !strings.HasPrefix(parsed.WebURL, "http://") {
		return "", instrument.NewError("unavailable", "gitlab revert merge request API response carried no merge request URL")
	}
	return parsed.WebURL, nil
}
