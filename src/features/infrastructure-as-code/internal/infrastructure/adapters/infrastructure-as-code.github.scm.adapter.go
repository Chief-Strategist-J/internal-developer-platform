/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE GITHUB SCM ADAPTER (V.3 role 11, I-146)

1. Purpose:
   - REAL SCMPort adapter that commits the generated stack config through the GitHub contents API at a deterministic path.
2. Invariants:
   - Idempotent: the branch history of the file is scanned for the key trailer first; a hit returns that commit and writes nothing.
   - An existing file is updated with its current blob sha; a missing file is created. Token travels only in the Authorization header.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/kernel"
)

type GitHubSCMAdapter struct {
	scmTransport
}

func NewGitHubSCMAdapter(target contracts.SCMTarget, layout SCMLayout, exec *resilience.ResilienceExecutor) *GitHubSCMAdapter {
	return &GitHubSCMAdapter{newSCMTransport(target, layout, exec)}
}

func (a *GitHubSCMAdapter) headers() map[string]string {
	return map[string]string{"Authorization": "Bearer " + a.target.Token, "Accept": "application/vnd.github+json"}
}

type githubCommitWire struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
	} `json:"commit"`
}

func (a *GitHubSCMAdapter) findCommit(ctx context.Context, file, key string) (string, error) {
	q := url.Values{"sha": {a.target.Branch}, "path": {file}, "per_page": {strconv.Itoa(scmHistoryLimit)}}
	var commits []githubCommitWire
	if _, err := a.call(ctx, scmRequest{method: http.MethodGet, target: a.target.BaseURL + "/repos/" + a.target.Repository + "/commits?" + q.Encode(), headers: a.headers(), out: &commits}); err != nil {
		return "", err
	}
	for _, c := range commits {
		if scmHasKey(c.Commit.Message, key) {
			return c.SHA, nil
		}
	}
	return "", nil
}

func (a *GitHubSCMAdapter) fileSHA(ctx context.Context, contentsURL string) (string, error) {
	var file struct {
		SHA string `json:"sha"`
	}
	if _, err := a.call(ctx, scmRequest{method: http.MethodGet, target: contentsURL + "?ref=" + url.QueryEscape(a.target.Branch), headers: a.headers(), out: &file}); err != nil {
		return "", err
	}
	return file.SHA, nil
}

func (a *GitHubSCMAdapter) CommitConfig(ctx context.Context, run contracts.Run, config, key string) (string, error) {
	file := a.filePath(run)
	if ref, err := a.findCommit(ctx, file, key); err != nil || ref != "" {
		return ref, err
	}
	contentsURL := a.target.BaseURL + "/repos/" + a.target.Repository + "/contents/" + escapeSegments(file)
	sha, err := a.fileSHA(ctx, contentsURL)
	if err != nil {
		return "", err
	}
	body := map[string]any{"message": scmMessage(run, key), "content": base64.StdEncoding.EncodeToString([]byte(config)), "branch": a.target.Branch}
	if sha != "" {
		body["sha"] = sha
	}
	var out struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if _, err := a.call(ctx, scmRequest{method: http.MethodPut, target: contentsURL, headers: a.headers(), in: body, out: &out}); err != nil {
		return "", err
	}
	if out.Commit.SHA == "" {
		return "", &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "scm returned no commit"}
	}
	return out.Commit.SHA, nil
}
