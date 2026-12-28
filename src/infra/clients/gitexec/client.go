/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LOCAL GO-GIT EXECUTION CLIENT (5.G, go-git/v5)

 1. Role:
    - Executes isolated local Git operations (clone, fetch, checkout, pull, commit, push, status, compare) via go-git/v5 without shell exec or hooks.
 2. Invariants:
    - Credentials live only in memory for the call and are zeroized in defer; remote errors and logs are scrubbed before return. Zero inline comments below this header.
*/
package gitexec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	defaultRemoteName  = "origin"
	defaultLogMaxBytes = 1048576
	dirPerm            = 0o750
	filePerm           = 0o640
)

type Client struct {
	cfg Config
}

func NewClient(cfg Config) *Client {
	installSafeTransport()
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTransportTimeout
	}
	if cfg.MaxLogBytes <= 0 {
		cfg.MaxLogBytes = defaultLogMaxBytes
	}
	return &Client{cfg: cfg}
}

func (c *Client) prepareRemote(ctx context.Context, req OperationRequest) (context.Context, context.CancelFunc, string, error) {
	if err := CheckRemoteURL(ctx, req.Repo.RemoteURL, req.Repo.AllowedHosts, c.cfg.AllowInsecureLoopback); err != nil {
		return ctx, func() {}, "", err
	}
	dir, err := ResolveWorkspaceDir(c.cfg.WorkspaceRoot, req.Repo.WorkspaceRelPath)
	if err != nil {
		return ctx, func() {}, "", err
	}
	rctx := withLoopbackPolicy(ctx, c.cfg.AllowInsecureLoopback)
	cctx, cancel := context.WithTimeout(rctx, c.cfg.Timeout)
	return cctx, cancel, dir, nil
}

func basicAuth(a Auth) transport.AuthMethod {
	if a.Token == "" {
		return nil
	}
	user := a.Username
	if user == "" {
		user = "x-access-token"
	}
	return &githttp.BasicAuth{Username: user, Password: a.Token}
}

func caBytes(a Auth) []byte {
	if a.CAPEM == "" {
		return nil
	}
	return []byte(a.CAPEM)
}

func mapGitError(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, transport.ErrAuthenticationRequired) || errors.Is(err, transport.ErrAuthorizationFailed) {
		return ErrAuthFailed
	}
	if errors.Is(err, git.ErrNonFastForwardUpdate) {
		return ErrConflict
	}
	if errors.Is(err, ErrPathUnsafe) || errors.Is(err, ErrHostBlocked) || errors.Is(err, ErrProtectedBranch) || errors.Is(err, ErrQuotaExceeded) || errors.Is(err, git.ErrEmptyCommit) {
		return err
	}
	return fmt.Errorf("git operation failed: %s", RedactSecrets(err.Error(), secrets...))
}

func (c *Client) Clone(ctx context.Context, req OperationRequest) (ExecResult, error) {
	defer req.Auth.Zeroize()
	cctx, cancel, dir, err := c.prepareRemote(ctx, req)
	defer cancel()
	if err != nil {
		return ExecResult{}, err
	}
	if mkErr := os.MkdirAll(filepath.Dir(dir), dirPerm); mkErr != nil {
		return ExecResult{}, ErrPathUnsafe
	}
	_, statErr := os.Stat(dir)
	existed := statErr == nil
	opts := &git.CloneOptions{
		URL: req.Repo.RemoteURL, Auth: basicAuth(req.Auth), CABundle: caBytes(req.Auth), SingleBranch: false,
	}
	if req.Branch != "" {
		opts.ReferenceName = plumbing.NewBranchReferenceName(req.Branch)
	}
	var repo *git.Repository
	err = instrument.ClientSpan(cctx, "gitexec.clone", func(sctx context.Context) error {
		var cErr error
		repo, cErr = git.PlainCloneContext(sctx, dir, false, opts)
		return cErr
	}, attribute.String("git.operation", "clone"))
	if err != nil {
		return ExecResult{}, cleanupFailedClone(dir, existed, mapGitError(err, req.Auth.Token))
	}
	return c.finalizeRepoResult(dir, repo, "clone", req.Auth.Token)
}

func cleanupFailedClone(dir string, existed bool, cause error) error {
	if !existed {
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			return errors.Join(cause, rmErr)
		}
	}
	return cause
}

func (c *Client) Fetch(ctx context.Context, req OperationRequest) (ExecResult, error) {
	defer req.Auth.Zeroize()
	cctx, cancel, dir, err := c.prepareRemote(ctx, req)
	defer cancel()
	if err != nil {
		return ExecResult{}, err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return ExecResult{}, err
	}
	err = instrument.ClientSpan(cctx, "gitexec.fetch", func(sctx context.Context) error {
		return repo.FetchContext(sctx, &git.FetchOptions{
			RemoteName: defaultRemoteName, Auth: basicAuth(req.Auth), CABundle: caBytes(req.Auth),
		})
	}, attribute.String("git.operation", "fetch"))
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return ExecResult{}, mapGitError(err, req.Auth.Token)
	}
	return c.finalizeRepoResult(dir, repo, "fetch", req.Auth.Token)
}

func (c *Client) Checkout(ctx context.Context, req OperationRequest) (ExecResult, error) {
	defer req.Auth.Zeroize()
	if _, err := ValidateRelativePath(req.Branch, false); err != nil {
		return ExecResult{}, ErrInvalid
	}
	dir, err := ResolveWorkspaceDir(c.cfg.WorkspaceRoot, req.Repo.WorkspaceRelPath)
	if err != nil {
		return ExecResult{}, err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return ExecResult{}, err
	}
	wt, err := repo.Worktree()
	if err != nil {
		return ExecResult{}, mapGitError(err)
	}
	err = wt.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName(req.Branch), Create: req.CreateBranch,
	})
	if err != nil {
		return ExecResult{}, mapGitError(err)
	}
	return c.finalizeRepoResult(dir, repo, "checkout", "")
}

func (c *Client) Pull(ctx context.Context, req OperationRequest) (ExecResult, error) {
	defer req.Auth.Zeroize()
	cctx, cancel, dir, err := c.prepareRemote(ctx, req)
	defer cancel()
	if err != nil {
		return ExecResult{}, err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return ExecResult{}, err
	}
	wt, err := repo.Worktree()
	if err != nil {
		return ExecResult{}, mapGitError(err)
	}
	opts := &git.PullOptions{RemoteName: defaultRemoteName, Auth: basicAuth(req.Auth), CABundle: caBytes(req.Auth)}
	if req.Branch != "" {
		opts.ReferenceName = plumbing.NewBranchReferenceName(req.Branch)
	}
	err = instrument.ClientSpan(cctx, "gitexec.pull", func(sctx context.Context) error {
		return wt.PullContext(sctx, opts)
	}, attribute.String("git.operation", "pull"))
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return ExecResult{}, mapGitError(err, req.Auth.Token)
	}
	return c.finalizeRepoResult(dir, repo, "pull", req.Auth.Token)
}

func (c *Client) Commit(_ context.Context, req OperationRequest) (ExecResult, error) {
	defer req.Auth.Zeroize()
	dir, repo, wt, branch, err := c.openWritableWorktree(req)
	if err != nil {
		return ExecResult{}, err
	}
	if err = CheckWriteQuota(dir, req.Files, c.cfg.MaxWorkspaceBytes); err != nil {
		return ExecResult{}, err
	}
	if err = writeWorktreeFiles(dir, wt, req.Files); err != nil {
		return ExecResult{}, err
	}
	name, email := commitIdentity(req.AuthorName, req.AuthorEmail)
	if _, err = wt.Commit(req.Message, &git.CommitOptions{Author: &object.Signature{Name: name, Email: email, When: time.Now().UTC()}}); err != nil {
		return ExecResult{}, mapGitError(err)
	}
	return c.finalizeRepoResult(dir, repo, "commit:"+branch, "")
}

func (c *Client) openWritableWorktree(req OperationRequest) (string, *git.Repository, *git.Worktree, string, error) {
	if strings.TrimSpace(req.Message) == "" || len(req.Files) == 0 {
		return "", nil, nil, "", ErrInvalid
	}
	dir, err := ResolveWorkspaceDir(c.cfg.WorkspaceRoot, req.Repo.WorkspaceRelPath)
	if err != nil {
		return "", nil, nil, "", err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return "", nil, nil, "", err
	}
	branch := currentBranchName(repo)
	if IsProtectedBranch(branch, req.DefaultBranch, req.ProtectedBranches) {
		return "", nil, nil, "", ErrProtectedBranch
	}
	wt, err := repo.Worktree()
	return dir, repo, wt, branch, mapGitError(err)
}

func writeWorktreeFiles(dir string, wt *git.Worktree, files []FileWrite) error {
	for _, f := range files {
		clean, err := ValidateRelativePath(f.Path, false)
		if err != nil {
			return err
		}
		target := filepath.Join(dir, clean)
		if err = ensureContained(dir, target); err != nil {
			return err
		}
		if err = os.MkdirAll(filepath.Dir(target), dirPerm); err != nil {
			return ErrPathUnsafe
		}
		if err = os.WriteFile(target, []byte(f.Content), filePerm); err != nil {
			return err
		}
		if _, err = wt.Add(filepath.ToSlash(clean)); err != nil {
			return err
		}
	}
	return nil
}

func commitIdentity(name, email string) (string, string) {
	if strings.TrimSpace(name) == "" {
		name = "idp-platform"
	}
	if strings.TrimSpace(email) == "" {
		email = "platform@idp.internal"
	}
	return name, email
}

func (c *Client) Push(ctx context.Context, req OperationRequest) (ExecResult, error) {
	defer req.Auth.Zeroize()
	cctx, cancel, dir, err := c.prepareRemote(ctx, req)
	defer cancel()
	if err != nil {
		return ExecResult{}, err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return ExecResult{}, err
	}
	branch := req.Branch
	if branch == "" {
		branch = currentBranchName(repo)
	}
	if IsProtectedBranch(branch, req.DefaultBranch, req.ProtectedBranches) {
		return ExecResult{}, ErrProtectedBranch
	}
	spec := config.RefSpec(fmt.Sprintf("refs/heads/%s:refs/heads/%s", branch, branch))
	err = instrument.ClientSpan(cctx, "gitexec.push", func(sctx context.Context) error {
		return repo.PushContext(sctx, &git.PushOptions{
			RemoteName: defaultRemoteName, Auth: basicAuth(req.Auth), CABundle: caBytes(req.Auth), RefSpecs: []config.RefSpec{spec}, Force: false,
		})
	}, attribute.String("git.operation", "push"))
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return ExecResult{}, mapGitError(err, req.Auth.Token)
	}
	return c.finalizeRepoResult(dir, repo, "push", req.Auth.Token)
}

func (c *Client) Status(_ context.Context, req OperationRequest) (StatusResult, error) {
	dir, err := ResolveWorkspaceDir(c.cfg.WorkspaceRoot, req.Repo.WorkspaceRelPath)
	if err != nil {
		return StatusResult{}, err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return StatusResult{}, err
	}
	return collectStatus(repo)
}

func (c *Client) Compare(ctx context.Context, req OperationRequest) (ExecResult, error) {
	if strings.TrimSpace(req.BaseBranch) == "" || strings.TrimSpace(req.HeadBranch) == "" {
		return ExecResult{}, ErrInvalid
	}
	dir, err := ResolveWorkspaceDir(c.cfg.WorkspaceRoot, req.Repo.WorkspaceRelPath)
	if err != nil {
		return ExecResult{}, err
	}
	repo, err := openWorkspaceRepo(dir)
	if err != nil {
		return ExecResult{}, err
	}
	return computePatch(ctx, repo, req, c.cfg.MaxLogBytes)
}

func computePatch(ctx context.Context, repo *git.Repository, req OperationRequest, maxBytes int) (ExecResult, error) {
	baseCommit, err := resolveRefCommit(repo, req.BaseBranch)
	if err != nil {
		return ExecResult{}, err
	}
	headCommit, err := resolveRefCommit(repo, req.HeadBranch)
	if err != nil {
		return ExecResult{}, err
	}
	patch, err := baseCommit.PatchContext(ctx, headCommit)
	if err != nil {
		return ExecResult{}, mapGitError(err)
	}
	text := patch.String()
	if len(text) > maxBytes {
		text = text[:maxBytes]
	}
	st, stErr := collectStatus(repo)
	if stErr != nil {
		return ExecResult{}, stErr
	}
	return ExecResult{
		Branch: st.Branch, CommitSHA: st.HeadSHA, Status: st,
		Compare: CompareResult{BaseRef: req.BaseBranch, HeadRef: req.HeadBranch, Patch: text, FilesChanged: len(patch.FilePatches())},
		Logs:    BoundLogs([]LogEntry{{Stream: "stdout", Chunk: "compared " + req.BaseBranch + ".." + req.HeadBranch}}, maxBytes),
	}, nil
}

func resolveRefCommit(repo *git.Repository, ref string) (*object.Commit, error) {
	hash, err := repo.ResolveRevision(plumbing.Revision(ref))
	if err != nil {
		return nil, mapGitError(err)
	}
	c, err := repo.CommitObject(*hash)
	return c, mapGitError(err)
}

func openWorkspaceRepo(dir string) (*git.Repository, error) {
	repo, err := git.PlainOpen(dir)
	if errors.Is(err, git.ErrRepositoryNotExists) {
		return nil, ErrWorkspaceMissing
	}
	return repo, mapGitError(err)
}

func currentBranchName(repo *git.Repository) string {
	head, err := repo.Head()
	if err != nil || !head.Name().IsBranch() {
		return ""
	}
	return head.Name().Short()
}

func collectStatus(repo *git.Repository) (StatusResult, error) {
	out := StatusResult{Modified: []string{}, Untracked: []string{}, Staged: []string{}}
	if head, err := repo.Head(); err == nil {
		out.HeadSHA = head.Hash().String()
		if head.Name().IsBranch() {
			out.Branch = head.Name().Short()
		}
	}
	wt, err := repo.Worktree()
	if err != nil {
		return out, mapGitError(err)
	}
	st, err := wt.Status()
	if err != nil {
		return out, mapGitError(err)
	}
	out.Clean = st.IsClean()
	appendStatusPaths(&out, st)
	return out, nil
}

func appendStatusPaths(out *StatusResult, st git.Status) {
	for path, fs := range st {
		if fs.Worktree == git.Untracked {
			out.Untracked = append(out.Untracked, path)
		} else if fs.Worktree != git.Unmodified {
			out.Modified = append(out.Modified, path)
		}
		if fs.Staging != git.Unmodified && fs.Staging != git.Untracked {
			out.Staged = append(out.Staged, path)
		}
	}
}

func (c *Client) finalizeRepoResult(dir string, repo *git.Repository, op, secret string) (ExecResult, error) {
	if err := CheckWorkspaceQuota(dir, c.cfg.MaxWorkspaceBytes); err != nil {
		return ExecResult{}, err
	}
	st, err := collectStatus(repo)
	if err != nil {
		return ExecResult{}, err
	}
	logs := BoundLogs([]LogEntry{{Stream: "system", Chunk: fmt.Sprintf("%s completed on %s (%s)", op, st.Branch, st.HeadSHA)}}, c.cfg.MaxLogBytes, secret)
	return ExecResult{Branch: st.Branch, CommitSHA: st.HeadSHA, Status: st, Logs: logs}, nil
}
