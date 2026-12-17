/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL GITHUB EXPLORER & SYNC SERVICE (V.3 role 06)

 1. Role:
    - GitHub operations: OAuth code exchange into secrets-management, org discovery, remote repository listing & sync, branch/commit/compare/protection inspection.
 2. Invariants:
    - All provider calls execute outside DB transactions with bounded timeouts; vendor credential failures degrade active connections once.
    - Zero raw tokens returned or logged. Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"
	"internal-developer-platform/src/shared/snapshot"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/ports"
)

type OAuthExchanger interface {
	ExchangeOAuth(ctx context.Context, cmd contracts.ExchangeOAuthCommand) (string, contracts.Identity, error)
}

type explorerRegistry interface {
	Explorer(kind string) (ports.GitExplorer, bool)
}

func (s *SourceControlService) explorer(kind string) (ports.GitExplorer, error) {
	if reg, ok := s.providers.(explorerRegistry); ok {
		if exp, found := reg.Explorer(kind); found {
			return exp, nil
		}
	}
	p, ok := s.providers.Provider(kind)
	if !ok {
		return nil, contracts.ErrUnsupportedProvider
	}
	exp, ok := p.(ports.GitExplorer)
	if !ok {
		return nil, contracts.ErrUnsupportedProvider
	}
	return exp, nil
}

func (s *SourceControlService) connectionExplorer(ctx context.Context, tenantID, connID string) (contracts.Connection, ports.GitExplorer, contracts.ProviderTarget, error) {
	if err := s.outbound(); err != nil {
		return contracts.Connection{}, nil, contracts.ProviderTarget{}, err
	}
	var conn contracts.Connection
	err := s.repo.RunTenant(ctx, tenantID, func(ctx context.Context) (e error) {
		conn, e = s.lockUsable(ctx, tenantID, connID)
		return e
	})
	if err != nil {
		return conn, nil, contracts.ProviderTarget{}, err
	}
	exp, err := s.explorer(conn.Provider)
	if err != nil {
		return conn, nil, contracts.ProviderTarget{}, err
	}
	target, err := s.target(ctx, conn)
	return conn, exp, target, err
}

func (s *SourceControlService) repoExplorer(ctx context.Context, tenantID, repoID string) (contracts.Repository, contracts.Connection, ports.GitExplorer, contracts.ProviderTarget, error) {
	if err := s.outbound(); err != nil {
		return contracts.Repository{}, contracts.Connection{}, nil, contracts.ProviderTarget{}, err
	}
	repo, conn, err := s.repositoryAndConnection(ctx, contracts.Ref{TenantID: tenantID, PublicID: repoID})
	if err != nil {
		return repo, conn, nil, contracts.ProviderTarget{}, err
	}
	exp, err := s.explorer(conn.Provider)
	if err != nil {
		return repo, conn, nil, contracts.ProviderTarget{}, err
	}
	target, err := s.target(ctx, conn)
	return repo, conn, exp, target, err
}

func (s *SourceControlService) ExchangeGitHubOAuth(ctx context.Context, cmd contracts.ExchangeOAuthCommand) (contracts.OAuthExchangeResult, error) {
	var out contracts.OAuthExchangeResult
	err := s.observe(ctx, contracts.OpExchangeOAuth, func(ctx context.Context) error {
		if err := cmd.Normalize(s.cfg); err != nil {
			return err
		}
		p, err := s.provider("github")
		if err != nil {
			return err
		}
		ex, ok := p.(OAuthExchanger)
		if !ok {
			return contracts.ErrUnsupportedAuth
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		rawToken, id, err := ex.ExchangeOAuth(cctx, cmd)
		if err != nil {
			return err
		}
		ref, err := s.secrets.Store(ctx, cmd.TenantID, cmd.SecretName, contracts.NewCredential(rawToken))
		if err != nil {
			return contracts.ErrSecretUnresolved
		}
		out = contracts.OAuthExchangeResult{Provider: "github", Login: id.Login, CredentialRef: ref}
		return s.storeOAuthAudit(ctx, cmd, ref)
	})
	return out, err
}

func (s *SourceControlService) storeOAuthAudit(ctx context.Context, cmd contracts.ExchangeOAuthCommand, ref string) error {
	return s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		return s.audit(ctx, auditRecord{
			eventType: contracts.EventOAuthExchanged, tenantID: cmd.TenantID,
			aggregateType: contracts.AggregateConnection, aggregateID: ref,
			payload: contracts.AuditPayload{Actor: cmd.Actor, Provider: "github", Resource: ref},
		})
	})
}

func (s *SourceControlService) ListOrganizations(ctx context.Context, ref contracts.Ref) ([]contracts.Organization, error) {
	var out []contracts.Organization
	err := s.observe(ctx, contracts.OpListOrgs, func(ctx context.Context) error {
		conn, exp, target, err := s.connectionExplorer(ctx, ref.TenantID, ref.PublicID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = exp.ListOrganizations(cctx, target)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListRemoteRepositories(ctx context.Context, ref contracts.Ref, org string, page contracts.ExplorerPage) ([]contracts.RemoteRepository, error) {
	var out []contracts.RemoteRepository
	err := s.observe(ctx, contracts.OpListRemoteRepos, func(ctx context.Context) error {
		conn, exp, target, err := s.connectionExplorer(ctx, ref.TenantID, ref.PublicID)
		if err != nil {
			return err
		}
		key := fmt.Sprintf("remote-repositories|%s|%s|%d|%d", ref.PublicID, org, page.Page, page.PerPage)
		out, _, err = snapshot.Cached(ctx, s.snapshots, ref.TenantID, key, func(ctx context.Context) ([]contracts.RemoteRepository, error) {
			cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
			defer cancel()
			repos, err := exp.ListRemoteRepositories(cctx, target, org, page)
			if err != nil {
				return nil, s.noteFailure(ctx, conn, err)
			}
			return repos, nil
		})
		return err
	})
	return out, err
}

func (s *SourceControlService) SyncRepositories(ctx context.Context, cmd contracts.SyncRepositoriesCommand) ([]contracts.Repository, error) {
	var synced []contracts.Repository
	err := s.observe(ctx, contracts.OpSyncRepositories, func(ctx context.Context) error {
		remote, err := s.allRemoteRepositories(snapshot.WithHardRefresh(ctx), cmd)
		if err != nil {
			return err
		}
		purposes := cmd.Purposes
		if s.cfg.PublicBaseURL == "" {
			purposes = contracts.WithoutPurpose(purposes, contracts.PurposeWebhook)
		}
		for _, item := range remote {
			repo, regErr := s.RegisterRepository(ctx, contracts.RegisterRepository{
				TenantID: cmd.TenantID, Actor: cmd.Actor, ConnectionID: cmd.ConnectionID,
				Owner: item.Owner, Name: item.Name, BranchPolicy: cmd.BranchPolicy, Purposes: purposes,
			})
			if regErr == nil {
				synced = append(synced, repo)
			} else if !errors.Is(regErr, contracts.ErrDuplicate) {
				return regErr
			}
		}
		return nil
	})
	return synced, err
}

func (s *SourceControlService) allRemoteRepositories(ctx context.Context, cmd contracts.SyncRepositoriesCommand) ([]contracts.RemoteRepository, error) {
	ref := contracts.Ref{TenantID: cmd.TenantID, PublicID: cmd.ConnectionID}
	var all []contracts.RemoteRepository
	for page := 1; ; page++ {
		repos, err := s.ListRemoteRepositories(ctx, ref, cmd.Org, contracts.ExplorerPage{Page: page, PerPage: s.cfg.MaxListLimit})
		if err != nil {
			return nil, err
		}
		all = append(all, repos...)
		if len(repos) < s.cfg.MaxListLimit {
			return all, nil
		}
	}
}

func (s *SourceControlService) ListBranches(ctx context.Context, q contracts.BranchQuery) ([]contracts.BranchDetail, error) {
	var out []contracts.BranchDetail
	err := s.observe(ctx, contracts.OpListBranches, func(ctx context.Context) error {
		repo, conn, exp, target, err := s.repoExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = exp.ListBranches(cctx, target, repo.Owner, repo.Name, q.Page)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) GetBranch(ctx context.Context, q contracts.BranchQuery) (contracts.BranchDetail, error) {
	var out contracts.BranchDetail
	err := s.observe(ctx, contracts.OpGetBranch, func(ctx context.Context) error {
		repo, conn, exp, target, err := s.repoExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = exp.GetBranch(cctx, target, repo.Owner, repo.Name, q.Branch)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) ListCommits(ctx context.Context, q contracts.CommitQuery) ([]contracts.CommitSummary, error) {
	var out []contracts.CommitSummary
	err := s.observe(ctx, contracts.OpListCommits, func(ctx context.Context) error {
		repo, conn, exp, target, err := s.repoExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		if ce, ok := s.commitExplorer(conn.Provider); ok {
			out, err = ce.ListCommitsPage(cctx, target, repo, q)
		} else {
			out, err = exp.ListCommits(cctx, target, repo.Owner, repo.Name, q.Branch)
		}
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) CompareRefs(ctx context.Context, q contracts.CompareQuery) (contracts.CompareResult, error) {
	var out contracts.CompareResult
	err := s.observe(ctx, contracts.OpCompareRefs, func(ctx context.Context) error {
		if err := q.Normalize(); err != nil {
			return err
		}
		repo, conn, exp, target, err := s.repoExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = exp.CompareRefs(cctx, target, q, repo.Owner, repo.Name)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) GetBranchProtection(ctx context.Context, q contracts.BranchQuery) (contracts.BranchProtection, error) {
	var out contracts.BranchProtection
	err := s.observe(ctx, contracts.OpGetProtection, func(ctx context.Context) error {
		repo, conn, exp, target, err := s.repoExplorer(ctx, q.TenantID, q.RepositoryID)
		if err != nil {
			return err
		}
		cctx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
		defer cancel()
		out, err = exp.GetBranchProtection(cctx, target, repo.Owner, repo.Name, q.Branch)
		if err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}
