/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing GITOPS MANIFEST ADAPTER

  - Clone, commit and push one manifest; the token is only sent to an allowed host.
  - A failed push has an unknown outcome and is never reported as failed.
*/
package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/go-git/go-git/v5"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/gitexec"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var _ ports.ManifestRepositoryPort = (*GitOpsManifestAdapter)(nil)

const (
	workspaceName = "repo"
	workspaceGlob = "idp-routing-*"
)

type GitOpsOptions struct {
	Token   string
	Timeout int
}

type GitOpsManifestAdapter struct {
	options GitOpsOptions
	clock   ports.ClockPort
}

func NewGitOpsManifestAdapter(options GitOpsOptions, clock ports.ClockPort) *GitOpsManifestAdapter {
	return &GitOpsManifestAdapter{options: options, clock: clock}
}

func (a *GitOpsManifestAdapter) request(settings contracts.DeliverySettings, manifest ports.Manifest) gitexec.OperationRequest {
	return gitexec.OperationRequest{
		Repo:    gitexec.RepoRef{RemoteURL: settings.GitRepositoryURL, AllowedHosts: manifest.AllowedHosts, WorkspaceRelPath: workspaceName},
		Auth:    gitexec.Auth{Token: a.options.Token},
		Branch:  settings.GitRef,
		Files:   []gitexec.FileWrite{{Path: manifest.Path, Content: string(manifest.Content)}},
		Message: manifest.Message,
	}
}

func (a *GitOpsManifestAdapter) CommitManifest(ctx context.Context, settings contracts.DeliverySettings, manifest ports.Manifest) (string, error) {
	if len(manifest.AllowedHosts) == 0 {
		return "", errors.New("no GitOps host is allowed")
	}
	root, err := os.MkdirTemp("", workspaceGlob)
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(root) }()
	timeout := a.clock.After(a.options.Timeout).Sub(a.clock.Now())
	client := gitexec.NewClient(gitexec.Config{WorkspaceRoot: root, Timeout: timeout})
	cloned, err := client.Clone(ctx, a.request(settings, manifest))
	if err != nil {
		return "", fmt.Errorf("clone gitops repository: %w", err)
	}
	committed, err := client.Commit(ctx, a.request(settings, manifest))
	if errors.Is(err, git.ErrEmptyCommit) {
		return cloned.CommitSHA, nil
	}
	if err != nil {
		return "", fmt.Errorf("commit manifest: %w", err)
	}
	if _, err := client.Push(ctx, a.request(settings, manifest)); err != nil {
		return "", sharedErrors.NewDeadlineExceededError("the push outcome is unknown: " + err.Error())
	}
	return committed.CommitSHA, nil
}
