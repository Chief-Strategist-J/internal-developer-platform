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

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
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
		if err := q.Normalize(); err != nil {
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
		if err := q.Normalize(); err != nil {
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
		if err := q.Normalize(); err != nil {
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
		if err := q.Normalize(); err != nil {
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
		if err := q.Normalize(); err != nil {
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
