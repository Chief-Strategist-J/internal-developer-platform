/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE GITLAB SCM ADAPTER (V.3 role 11, I-146)

1. Purpose:
   - REAL SCMPort adapter that commits the generated stack config through the GitLab repository commits API at a deterministic path.
2. Invariants:
   - Idempotent: the branch history of the file is scanned for the key trailer first; a hit returns that commit and writes nothing.
   - The action is create or update depending on whether the file exists on the branch. Token travels only in the PRIVATE-TOKEN header.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/shared/kernel"
)

const (
	gitlabActionCreate = "create"
	gitlabActionUpdate = "update"
)

type GitLabSCMAdapter struct {
	scmTransport
}

func NewGitLabSCMAdapter(target contracts.SCMTarget, layout SCMLayout, exec *resilience.ResilienceExecutor) *GitLabSCMAdapter {
	return &GitLabSCMAdapter{newSCMTransport(target, layout, exec)}
}

func (a *GitLabSCMAdapter) headers() map[string]string {
	return map[string]string{"PRIVATE-TOKEN": a.target.Token}
}

func (a *GitLabSCMAdapter) project() string {
	return a.target.BaseURL + "/projects/" + url.PathEscape(a.target.Repository)
}

func (a *GitLabSCMAdapter) findCommit(ctx context.Context, file, key string) (string, error) {
	q := url.Values{"ref_name": {a.target.Branch}, "path": {file}, "per_page": {strconv.Itoa(scmHistoryLimit)}}
	var commits []struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	}
	if _, err := a.call(ctx, scmRequest{method: http.MethodGet, target: a.project() + "/repository/commits?" + q.Encode(), headers: a.headers(), out: &commits}); err != nil {
		return "", err
	}
	for _, c := range commits {
		if scmHasKey(c.Message, key) {
			return c.ID, nil
		}
	}
	return "", nil
}

func (a *GitLabSCMAdapter) exists(ctx context.Context, file string) (bool, error) {
	q := url.Values{"ref": {a.target.Branch}}
	status, err := a.call(ctx, scmRequest{method: http.MethodGet, target: a.project() + "/repository/files/" + url.PathEscape(file) + "?" + q.Encode(), headers: a.headers()})
	return status != http.StatusNotFound, err
}

func (a *GitLabSCMAdapter) CommitConfig(ctx context.Context, run contracts.Run, config, key string) (string, error) {
	file := a.filePath(run)
	if ref, err := a.findCommit(ctx, file, key); err != nil || ref != "" {
		return ref, err
	}
	found, err := a.exists(ctx, file)
	if err != nil {
		return "", err
	}
	action := gitlabActionCreate
	if found {
		action = gitlabActionUpdate
	}
	body := map[string]any{
		"branch": a.target.Branch, "commit_message": scmMessage(run, key),
		"actions": []map[string]string{{"action": action, "file_path": file, "content": config}},
	}
	var out struct {
		ID string `json:"id"`
	}
	if _, err := a.call(ctx, scmRequest{method: http.MethodPost, target: a.project() + "/repository/commits", headers: a.headers(), in: body, out: &out}); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "scm returned no commit"}
	}
	return out.ID, nil
}
