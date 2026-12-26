/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL GITEXEC ADAPTER (5.G, V.3 role 11, I-147)

 1. Role:
    - Adapts src/infra/clients/gitexec.Client to ports.LocalGitExecutor with remote URL construction, credential zeroization, and typed error mapping.
 2. Invariants:
    - Credentials live only in memory for the single operation; gitexec errors map to typed domain errors without leaking secrets. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/infra/clients/gitexec"
	"internal-developer-platform/src/infra/observability/instrument"
)

type GitExecAdapter struct {
	client *gitexec.Client
	cfg    contracts.Config
}

func NewGitExecAdapter(cfg contracts.Config) *GitExecAdapter {
	client := gitexec.NewClient(gitexec.Config{
		WorkspaceRoot:         cfg.LocalWorkspaceRoot,
		MaxWorkspaceBytes:     cfg.MaxWorkspaceBytes,
		Timeout:               contracts.Seconds(max(1, cfg.LocalJobTimeoutSeconds)),
		MaxLogBytes:           cfg.LocalLogMaxBytes,
		AllowInsecureLoopback: cfg.AllowInsecureLoopback,
	})
	return &GitExecAdapter{client: client, cfg: cfg}
}

func (a *GitExecAdapter) ExecuteJob(ctx context.Context, target contracts.ProviderTarget, repo contracts.Repository, ws contracts.LocalWorkspace, job contracts.ExecutionJob) (contracts.LocalGitResult, []contracts.ExecutionLog, error) {
	req := a.buildRequest(target, repo, ws, job)
	defer req.Auth.Zeroize()
	res, err := instrument.SpanResult(ctx, contracts.SpanGitExecPrefix+job.Operation, func(ctx context.Context) (gitexec.ExecResult, error) {
		out, err := a.dispatchOp(ctx, job.Operation, req)
		return out, originateGitExec(err)
	})
	if err != nil {
		return contracts.LocalGitResult{}, nil, err
	}
	return mapExecResult(res), mapExecLogs(res.Logs, job.PublicID), nil
}

func (a *GitExecAdapter) Status(ctx context.Context, ws contracts.LocalWorkspace) (contracts.LocalGitStatus, error) {
	st, err := instrument.SpanResult(ctx, contracts.SpanGitExecStatus, func(ctx context.Context) (gitexec.StatusResult, error) {
		out, err := a.client.Status(ctx, gitexec.OperationRequest{
			Repo: gitexec.RepoRef{TenantID: ws.TenantID, UserID: ws.OwnerSubjectID, RepositoryID: ws.RepositoryID, WorkspaceRelPath: ws.RelPath},
		})
		return out, originateGitExec(err)
	})
	if err != nil {
		return contracts.LocalGitStatus{}, err
	}
	return contracts.LocalGitStatus{
		WorkspaceID: ws.PublicID, RepositoryID: ws.RepositoryID, State: ws.State,
		Branch: st.Branch, HeadSHA: st.HeadSHA, Clean: st.Clean,
		Modified: st.Modified, Untracked: st.Untracked, Staged: st.Staged,
	}, nil
}

func (a *GitExecAdapter) buildRequest(target contracts.ProviderTarget, repo contracts.Repository, ws contracts.LocalWorkspace, job contracts.ExecutionJob) gitexec.OperationRequest {
	files := make([]gitexec.FileWrite, 0, len(job.Params.Files))
	for _, f := range job.Params.Files {
		files = append(files, gitexec.FileWrite{Path: f.Path, Content: f.Content})
	}
	tok := target.Credentials[contracts.CredentialKeyToken].Reveal()
	return gitexec.OperationRequest{
		Repo: gitexec.RepoRef{
			TenantID: ws.TenantID, UserID: ws.OwnerSubjectID, RepositoryID: repo.PublicID,
			WorkspaceRelPath: ws.RelPath, RemoteURL: repoRemoteURL(target, repo), AllowedHosts: remoteAllowedHosts(target),
		},
		Auth:              gitexec.Auth{Username: "x-access-token", Token: tok, CAPEM: target.CAPEM.Reveal()},
		Branch:            job.Params.Branch,
		BaseBranch:        job.Params.BaseBranch,
		HeadBranch:        job.Params.HeadBranch,
		CreateBranch:      job.Params.CreateBranch,
		Files:             files,
		Message:           job.Params.Message,
		ProtectedBranches: a.cfg.ProtectedBranches,
		DefaultBranch:     repo.DefaultBranch,
	}
}

func (a *GitExecAdapter) dispatchOp(ctx context.Context, op string, req gitexec.OperationRequest) (gitexec.ExecResult, error) {
	switch op {
	case contracts.LocalOpClone:
		return a.client.Clone(ctx, req)
	case contracts.LocalOpFetch:
		return a.client.Fetch(ctx, req)
	case contracts.LocalOpCheckout:
		return a.client.Checkout(ctx, req)
	case contracts.LocalOpPull:
		return a.client.Pull(ctx, req)
	case contracts.LocalOpCommit:
		return a.client.Commit(ctx, req)
	case contracts.LocalOpPush:
		return a.client.Push(ctx, req)
	case contracts.LocalOpCompare:
		return a.client.Compare(ctx, req)
	default:
		return gitexec.ExecResult{}, gitexec.ErrInvalid
	}
}

func repoRemoteURL(target contracts.ProviderTarget, repo contracts.Repository) string {
	base := strings.TrimRight(target.BaseURL, "/")
	if strings.EqualFold(base, "https://api.github.com") {
		base = "https://github.com"
	}
	return base + "/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name) + ".git"
}

func remoteAllowedHosts(target contracts.ProviderTarget) []string {
	out := append([]string{}, target.Hosts...)
	out = append(out, target.Spec.CloudHosts...)
	out = append(out, target.Spec.WebHosts...)
	return out
}

func mapExecResult(res gitexec.ExecResult) contracts.LocalGitResult {
	return contracts.LocalGitResult{
		Branch: res.Branch, CommitSHA: res.CommitSHA,
		BaseRef: res.Compare.BaseRef, HeadRef: res.Compare.HeadRef,
		Patch: res.Compare.Patch, FilesChanged: res.Compare.FilesChanged,
	}
}

func mapExecLogs(logs []gitexec.LogEntry, jobID string) []contracts.ExecutionLog {
	out := make([]contracts.ExecutionLog, 0, len(logs))
	for i, l := range logs {
		out = append(out, contracts.ExecutionLog{JobID: jobID, Seq: i, Stream: l.Stream, Chunk: l.Chunk})
	}
	return out
}

func originateGitExec(err error) error {
	if err == nil {
		return nil
	}
	mapped := mapGitExecError(err)
	return instrument.Originate(contracts.ErrorType(mapped), fmt.Errorf("%w: %w", mapped, err))
}

func mapGitExecError(err error) error {
	switch {
	case errors.Is(err, gitexec.ErrPathUnsafe):
		return contracts.ErrPathUnsafe
	case errors.Is(err, gitexec.ErrHostBlocked):
		return contracts.ErrHostNotAllowed
	case errors.Is(err, gitexec.ErrProtectedBranch):
		return contracts.ErrProtectedBranch
	case errors.Is(err, gitexec.ErrQuotaExceeded):
		return contracts.ErrQuotaExceeded
	case errors.Is(err, gitexec.ErrWorkspaceMissing):
		return contracts.ErrWorkspaceMissing
	case errors.Is(err, gitexec.ErrAuthFailed):
		return contracts.ErrCredentialRejected
	case errors.Is(err, gitexec.ErrConflict):
		return contracts.ErrStaleBase
	default:
		return contracts.ErrProviderUnavailable
	}
}
