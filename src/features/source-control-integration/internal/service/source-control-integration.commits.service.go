/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMMIT EXPLORER SERVICE (5.D, H-31, OB-34)

 1. Role:
    - Commit Explorer operations: single commit details, commit files, bounded commit diff, commit workflow runs, and commit pull requests.
 2. Invariants:
    - All provider calls run outside DB transactions under bounded timeouts; vendor 401/403 degrades active connections once.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"internal-developer-platform/src/infra/observability/instrument"
	"path"
	"slices"

	"golang.org/x/sync/errgroup"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

type commitExplorerRegistry interface {
	CommitExplorer(kind string) (ports.CommitExplorer, bool)
}

func (s *SourceControlService) commitExplorer(kind string) (ports.CommitExplorer, bool) {
	if reg, ok := s.providers.(commitExplorerRegistry); ok {
		if ce, found := reg.CommitExplorer(kind); found {
			return ce, true
		}
	}
	p, ok := s.providers.Provider(kind)
	if !ok {
		return nil, false
	}
	ce, matches := p.(ports.CommitExplorer)
	return ce, matches
}

func (s *SourceControlService) repoCommitExplorer(ctx context.Context, tenantID, repoID string) (contracts.Repository, contracts.Connection, ports.CommitExplorer, contracts.ProviderTarget, error) {
	if err := s.outbound(); err != nil {
		return contracts.Repository{}, contracts.Connection{}, nil, contracts.ProviderTarget{}, err
	}
	repo, conn, err := s.repositoryAndConnection(ctx, contracts.Ref{TenantID: tenantID, PublicID: repoID})
	if err != nil {
		return repo, conn, nil, contracts.ProviderTarget{}, err
	}
	ce, ok := s.commitExplorer(conn.Provider)
	if !ok {
		return repo, conn, nil, contracts.ProviderTarget{}, contracts.ErrUnsupportedProvider
	}
	target, err := s.target(ctx, conn)
	return repo, conn, ce, target, err
}

func (s *SourceControlService) GetCommit(ctx context.Context, q contracts.CommitRefQuery) (contracts.CommitDetail, error) {
	var out contracts.CommitDetail
	err := s.observe(ctx, contracts.OpGetCommit, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCommitExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = ce.GetCommit(cctx, target, repo, q.SHA)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListCommitFiles(ctx context.Context, q contracts.CommitRefQuery) ([]contracts.CommitFile, error) {
	var out []contracts.CommitFile
	err := s.observe(ctx, contracts.OpListCommitFiles, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCommitExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		detail, err := ce.GetCommit(cctx, target, repo, q.SHA)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		out = detail.Files
		return nil
	})
	return out, err
}

func (s *SourceControlService) GetCommitDiff(ctx context.Context, q contracts.CommitRefQuery) (contracts.CommitDiff, error) {
	var out contracts.CommitDiff
	err := s.observe(ctx, contracts.OpGetCommitDiff, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCommitExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = ce.GetCommitDiff(cctx, target, repo, q.SHA)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListCommitWorkflowRuns(ctx context.Context, q contracts.CommitRefQuery) ([]contracts.WorkflowRunDetail, error) {
	var out []contracts.WorkflowRunDetail
	err := s.observe(ctx, contracts.OpListCommitWorkflows, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCommitExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = ce.ListCommitWorkflowRuns(cctx, target, repo, q)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListCommitPullRequests(ctx context.Context, q contracts.CommitRefQuery) ([]contracts.CommitPullRequest, error) {
	var out []contracts.CommitPullRequest
	err := s.observe(ctx, contracts.OpListCommitPRs, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCommitExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = ce.ListCommitPullRequests(cctx, target, repo, q)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListDockerfiles(ctx context.Context, q contracts.DockerfileQuery) ([]contracts.DockerfileEntry, contracts.DiscoveryMeta, error) {
	var out []contracts.DockerfileEntry
	var meta contracts.DiscoveryMeta
	err := s.observe(ctx, contracts.OpListDockerfiles, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		acc, err := s.repoAccessFor(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		listing, err := s.listRepoTree(ctx, acc, ports.TreeScope{TenantID: q.TenantID, RepoID: q.RepositoryID, Ref: acc.refOrDefault(q.Ref)})
		if err != nil {
			return err
		}
		out, meta = rules.FilterDockerfiles(listing.Paths, acc.repo.Name), listing.DiscoveryMeta
		return nil
	})
	return out, meta, err
}

type repoAccess struct {
	repo   contracts.Repository
	conn   contracts.Connection
	ce     ports.CommitExplorer
	target contracts.ProviderTarget
}

func (a repoAccess) refOrDefault(ref string) string {
	if ref == "" {
		return a.repo.DefaultBranch
	}
	return ref
}

func (s *SourceControlService) repoAccessFor(ctx context.Context, tenantID, repoID string) (repoAccess, error) {
	repo, conn, ce, target, err := s.repoCommitExplorer(ctx, tenantID, repoID)
	return repoAccess{repo: repo, conn: conn, ce: ce, target: target}, err
}

func (s *SourceControlService) listRepoTree(ctx context.Context, acc repoAccess, scope ports.TreeScope) (contracts.TreeListing, error) {
	now := s.rt.Clock.Now()
	if s.trees != nil {
		var cached contracts.TreeListing
		var hit bool
		if err := instrument.SpanWithDepth(ctx, contracts.SpanCacheGet, instrument.D3, func(ctx context.Context) error {
			event := contracts.EventCacheMiss
			if cached, hit = s.trees.Get(scope, now); hit {
				event = contracts.EventCacheHit
			}
			instrument.AddEvent(ctx, event)
			return nil
		}); err != nil {
			return contracts.TreeListing{}, err
		}
		if hit {
			return cached, nil
		}
	}
	cctx, cancel := s.bounded(ctx, contracts.TreeWalkTimeoutSeconds)
	defer cancel()
	listing, err := acc.ce.ListTreePaths(cctx, acc.target, acc.repo, scope.Ref)
	if err != nil {
		return listing, s.noteFailure(ctx, acc.conn, err)
	}
	if s.trees != nil {
		s.trees.Put(scope, listing, now)
	}
	return listing, nil
}

func (s *SourceControlService) InspectDockerfile(ctx context.Context, q contracts.DockerfileInspectQuery) (contracts.DockerfileDetail, error) {
	var out contracts.DockerfileDetail
	err := s.observe(ctx, contracts.OpInspectDockerfile, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		repo, conn, ce, target, err := s.repoCommitExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		file, err := ce.ReadRepoFile(cctx, target, repo, q.Ref, q.Path)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		out = rules.ParseDockerfile(file.Data)
		out.Truncated = out.Truncated || file.Size > len(file.Data)
		fillDockerfileIdentity(&out, q.Path, repo.Name)
		return nil
	})
	return out, err
}

func fillDockerfileIdentity(d *contracts.DockerfileDetail, filePath, repoName string) {
	d.Path, d.FileName, d.ContextDir = filePath, path.Base(filePath), path.Dir(filePath)
	d.SuggestedServiceName = rules.SuggestServiceName(d.ContextDir, repoName)
}

func (s *SourceControlService) ListServices(ctx context.Context, q contracts.ServicesQuery) ([]contracts.ServiceEntry, contracts.DiscoveryMeta, error) {
	var out []contracts.ServiceEntry
	var meta contracts.DiscoveryMeta
	err := s.observe(ctx, contracts.OpListServices, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, q.Normalize); err != nil {
			return err
		}
		acc, err := s.repoAccessFor(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		scope := ports.TreeScope{TenantID: q.TenantID, RepoID: q.RepositoryID, Ref: acc.refOrDefault(q.Ref)}
		listing, err := s.listRepoTree(ctx, acc, scope)
		if err != nil {
			return err
		}
		paths, dropped := rules.FilterComposeFiles(listing.Paths, contracts.MaxComposeFiles)
		files, failed := s.loadComposeFiles(ctx, acc, scope.Ref, paths)
		out = rules.FilterServices(rules.MergeServices(files, rules.FilterDockerfiles(listing.Paths, acc.repo.Name)), q.Q)
		meta = composeDiscoveryMeta(listing.DiscoveryMeta, failed, dropped)
		return nil
	})
	return out, meta, err
}

func composeDiscoveryMeta(base contracts.DiscoveryMeta, failed bool, dropped int) contracts.DiscoveryMeta {
	meta := contracts.DiscoveryMeta{Partial: base.Partial, Warnings: slices.Clone(base.Warnings)}
	if failed {
		meta.Partial, meta.Warnings = true, append(meta.Warnings, contracts.WarnComposeReadFailed)
	}
	if dropped > 0 {
		meta.Partial, meta.Warnings = true, append(meta.Warnings, contracts.WarnComposeFilesSkipped)
	}
	return meta
}

func (s *SourceControlService) loadComposeFiles(ctx context.Context, acc repoAccess, ref string, paths []string) ([]contracts.ComposeFile, bool) {
	cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
	defer cancel()
	return readComposeFiles(cctx, acc.ce, composeReadScope{target: acc.target, repo: acc.repo, ref: ref}, paths)
}

type composeReadScope struct {
	target contracts.ProviderTarget
	repo   contracts.Repository
	ref    string
}

var errComposeRead = errors.New(contracts.ComposeReadErrorMsg)

func readComposeFiles(ctx context.Context, ce ports.CommitExplorer, scope composeReadScope, paths []string) ([]contracts.ComposeFile, bool) {
	files := make([]contracts.ComposeFile, len(paths))
	var group errgroup.Group
	group.SetLimit(contracts.ComposeReadConcurrency)
	for i, p := range paths {
		group.Go(func() error {
			var err error
			files[i], err = readComposeFile(ctx, ce, scope, p)
			return err
		})
	}
	return files, group.Wait() != nil
}

func readComposeFile(ctx context.Context, ce ports.CommitExplorer, scope composeReadScope, p string) (contracts.ComposeFile, error) {
	content, err := ce.ReadRepoFile(ctx, scope.target, scope.repo, scope.ref, p)
	if err != nil || (len(content.Data) == 0 && content.Size > 0) {
		failed := rules.ParseComposeFile(p, nil, false)
		failed.ParseError = contracts.ComposeReadErrorMsg
		return failed, errComposeRead
	}
	data := content.Data
	truncated := len(data) > contracts.ComposeMaxBytes
	if truncated {
		data = data[:contracts.ComposeMaxBytes]
	}
	return rules.ParseComposeFile(p, data, truncated), nil
}
