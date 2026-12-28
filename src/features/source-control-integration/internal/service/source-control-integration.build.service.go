/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL BUILD SUPPORT SERVICE (V.3 role 07, AP-84, H-81)

 1. Role:
    - Serves the deployment orchestrator through app bridges: commit archive download, ci artifact read and the build workflow pull request proposal.
 2. Invariants:
    - Credentials are resolved inside the provider target and never returned. The proposal never writes the default branch, never force-pushes, requires an idempotency key and an open-pr plus write-branch purpose.
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/templates"
)

func (s *SourceControlService) buildSourceProvider(ctx context.Context, tenantID, repoID string) (contracts.Repository, contracts.Connection, ports.BuildSourceProvider, contracts.ProviderTarget, error) {
	if err := s.outbound(); err != nil {
		return contracts.Repository{}, contracts.Connection{}, nil, contracts.ProviderTarget{}, err
	}
	repo, conn, err := s.repositoryAndConnection(ctx, contracts.Ref{TenantID: tenantID, PublicID: repoID})
	if err != nil {
		return repo, conn, nil, contracts.ProviderTarget{}, err
	}
	p, ok := s.providers.Provider(conn.Provider)
	bp, matches := p.(ports.BuildSourceProvider)
	if !ok || !matches {
		return repo, conn, nil, contracts.ProviderTarget{}, contracts.ErrUnsupportedProvider
	}
	target, err := s.target(ctx, conn)
	return repo, conn, bp, target, err
}

func (s *SourceControlService) DownloadSourceArchive(ctx context.Context, q contracts.BuildArchiveQuery) ([]byte, error) {
	var out []byte
	err := s.observe(ctx, contracts.OpDownloadSourceArchive, func(ctx context.Context) error {
		repo, conn, bp, target, err := s.buildSourceProvider(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		if out, err = bp.DownloadArchive(cctx, target, repo, q.CommitSHA, q.MaxBytes); err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ReadBuildArtifact(ctx context.Context, q contracts.BuildArtifactQuery) (string, error) {
	var out string
	err := s.observe(ctx, contracts.OpReadBuildArtifact, func(ctx context.Context) error {
		repo, conn, bp, target, err := s.buildSourceProvider(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		artifactID, err := s.findArtifactID(ctx, q)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.CITimeoutSeconds)
		defer cancel()
		if out, err = bp.ReadArtifactFile(cctx, target, repo, artifactID, q.FileName); err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) findArtifactID(ctx context.Context, q contracts.BuildArtifactQuery) (string, error) {
	items, err := s.ListWorkflowRunArtifacts(ctx, contracts.WorkflowRunQuery{TenantID: q.TenantID, RepositoryID: q.RepositoryID, RunID: q.RunID})
	if err != nil {
		return "", err
	}
	for _, a := range items {
		if a.Name == q.ArtifactName && !a.Expired {
			return a.ArtifactID, nil
		}
	}
	return "", contracts.ErrNotFound
}

func (s *SourceControlService) ProposeBuildWorkflow(ctx context.Context, cmd contracts.BuildWorkflowProposalCommand) (contracts.BuildWorkflowProposal, error) {
	var out contracts.BuildWorkflowProposal
	err := s.observe(ctx, contracts.OpProposeBuildWorkflow, func(ctx context.Context) error {
		change := contracts.ChangeCommand{
			TenantID: cmd.TenantID, Actor: cmd.Actor, RepositoryID: cmd.RepositoryID, TargetBranch: cmd.BaseBranch,
			Path: templates.BuildWorkflowPath, Content: templates.BuildWorkflow, Message: contracts.BuildWorkflowCommitMsg, IdempotencyKey: cmd.IdempotencyKey,
		}
		if err := s.decide(ctx, contracts.SpanSchema, change.Normalize); err != nil {
			return err
		}
		res, err := s.proposeChange(ctx, change)
		out = contracts.BuildWorkflowProposal{PullRequestURL: res.URL, Branch: res.Branch, Replayed: res.Replayed}
		return err
	})
	return out, err
}

func (s *SourceControlService) proposeChange(ctx context.Context, cmd contracts.ChangeCommand) (contracts.ChangeOutcome, error) {
	repo, conn, err := s.resolveRepository(ctx, cmd)
	if err != nil {
		return contracts.ChangeOutcome{}, err
	}
	if !conn.Usable() || repo.State != contracts.RepositoryActive {
		return contracts.ChangeOutcome{}, contracts.ErrConnectionInactive
	}
	if !repo.AllowsPurpose(contracts.PurposeWriteBranch) || !repo.AllowsPurpose(contracts.PurposeOpenPR) {
		return contracts.ChangeOutcome{}, contracts.ErrInsufficientScope
	}
	req := contracts.ChangeRequest{
		Owner: repo.Owner, Repo: repo.Name, BaseBranch: cmd.TargetBranch, Branch: cmd.TargetBranch, Path: cmd.Path,
		Content: cmd.Content, Message: cmd.Message, Title: cmd.Message, Direct: false,
	}
	digest := rules.ParamsDigest(repo.PublicID, cmd.TargetBranch, cmd.Path, cmd.Content, cmd.Message, rules.ModePR)
	out, err := s.writeChange(ctx, changeContext{repo: repo, conn: conn}, cmd, req, digest)
	if err != nil {
		return out, s.noteFailure(ctx, conn, err)
	}
	return out, nil
}
