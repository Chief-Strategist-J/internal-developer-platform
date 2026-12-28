/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL REPOSITORIES SERVICE (V.3 role 06, SM-01)

 1. Role:
    - Register repositories under a connection, create or adopt the provider webhook with a generated per-repository secret, rotate that secret with an overlap window, remove repositories.
 2. Invariants:
    - A connection that is missing or owned by another tenant is not found (404), never forbidden.
    - Webhook secrets are generated here, stored through secrets-management and referenced by public id; they are never returned.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"
	"fmt"
	"internal-developer-platform/src/infra/observability/instrument"
	"strings"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/machines"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/shared/constants"
)

const secretParts = 2

func repositoryRecord(event string, repo contracts.Repository, actor, from string) auditRecord {
	return auditRecord{
		eventType: event, tenantID: repo.TenantID, aggregateType: contracts.AggregateRepository, aggregateID: repo.PublicID,
		payload: contracts.AuditPayload{Actor: actor, Resource: repo.PublicID, Repository: repo.FullName(), FromState: from, ToState: repo.State, Reason: repo.StateReason},
	}
}

func (s *SourceControlService) generateSecret() (contracts.Credential, error) {
	var raw strings.Builder
	for range secretParts {
		id, err := s.rt.IDs.NewID()
		if err != nil {
			return contracts.Credential{}, err
		}
		raw.WriteString(id)
	}
	return contracts.NewCredential(raw.String()), nil
}

func (s *SourceControlService) webhookURL(conn contracts.Connection) (string, error) {
	if s.cfg.PublicBaseURL == "" {
		return "", contracts.ErrPublicURLMissing
	}
	path := constants.EndpointSourceControlGitHubWebhook
	if conn.Provider != "github" {
		path = "/webhooks/" + conn.Provider + "/v1"
	}
	return strings.TrimRight(s.cfg.PublicBaseURL, "/") + path, nil
}

type repoContext struct {
	conn   contracts.Connection
	target contracts.ProviderTarget
	repo   contracts.Repository
}

func (s *SourceControlService) loadForRegister(ctx context.Context, cmd contracts.RegisterRepository) (contracts.Connection, error) {
	var conn contracts.Connection
	err := s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		var e error
		if conn, e = s.lockUsable(ctx, cmd.TenantID, cmd.ConnectionID); e != nil {
			return e
		}
		count, e := s.repo.CountRepositories(ctx, cmd.TenantID, conn.PublicID)
		if e != nil {
			return e
		}
		if e = rules.WithinLimit(count, s.cfg.MaxRepositoriesPerConnection); e != nil {
			return e
		}
		if _, e = s.repo.FindRepository(ctx, cmd.TenantID, conn.PublicID, cmd.Owner+"/"+cmd.Name); e == nil {
			return contracts.ErrDuplicate
		}
		return nil
	})
	return conn, err
}

func (s *SourceControlService) RegisterRepository(ctx context.Context, cmd contracts.RegisterRepository) (contracts.Repository, error) {
	var out contracts.Repository
	err := s.observe(ctx, contracts.OpRegisterRepository, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, func() error { return cmd.Normalize(s.cfg) }); err != nil {
			return err
		}
		conn, err := s.loadForRegister(ctx, cmd)
		if err != nil {
			return err
		}
		if out, err = s.inspectRepository(ctx, conn, cmd); err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return s.attachAndStore(ctx, conn, &out, cmd.Actor)
	})
	return out, err
}

func (s *SourceControlService) inspectRepository(ctx context.Context, conn contracts.Connection, cmd contracts.RegisterRepository) (contracts.Repository, error) {
	if err := s.outbound(); err != nil {
		return contracts.Repository{}, err
	}
	target, err := s.target(ctx, conn)
	if err != nil {
		return contracts.Repository{}, err
	}
	adapter, err := s.provider(conn.Provider)
	if err != nil {
		return contracts.Repository{}, err
	}
	ictx, cancel := s.bounded(ctx, s.cfg.VerifyTimeoutSeconds)
	defer cancel()
	info, err := adapter.RepositoryAccess(ictx, target, cmd.Owner, cmd.Name)
	if err != nil {
		return contracts.Repository{}, err
	}
	return s.repositoryFrom(conn, cmd, info)
}

func (s *SourceControlService) repositoryFrom(conn contracts.Connection, cmd contracts.RegisterRepository, info contracts.RepoInfo) (contracts.Repository, error) {
	granted := rules.SelectCapabilities(conn.Scopes, info.Capabilities)
	if missing := rules.MissingCapabilities(cmd.Purposes, granted); len(missing) > 0 {
		return contracts.Repository{}, instrument.Originate(contracts.ErrorType(contracts.ErrInsufficientScope), fmt.Errorf("%w: missing %s", contracts.ErrInsufficientScope, strings.Join(missing, ",")))
	}
	return s.newRepository(conn, cmd, info)
}

func (s *SourceControlService) newRepository(conn contracts.Connection, cmd contracts.RegisterRepository, info contracts.RepoInfo) (contracts.Repository, error) {
	id, public, err := s.newID(contracts.IDPrefixRepository)
	if err != nil {
		return contracts.Repository{}, err
	}
	now := s.rt.Clock.Now()
	return contracts.Repository{
		ID: id, PublicID: public, TenantID: conn.TenantID, ConnectionID: conn.PublicID, Owner: cmd.Owner, Name: cmd.Name,
		DefaultBranch: info.DefaultBranch, ServiceRef: cmd.ServiceRef, Purposes: cmd.Purposes, BranchPolicy: cmd.BranchPolicy,
		ProtectedBranches: cmd.ProtectedBranches, State: contracts.RepositoryActive, Version: 1, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (s *SourceControlService) attachAndStore(ctx context.Context, conn contracts.Connection, repo *contracts.Repository, actor string) error {
	if repo.AllowsPurpose(contracts.PurposeWebhook) {
		if err := s.attachWebhook(ctx, conn, repo); err != nil {
			return s.noteFailure(ctx, conn, err)
		}
	}
	err := s.repo.RunTenant(ctx, repo.TenantID, func(ctx context.Context) error {
		if err := s.repo.InsertRepository(ctx, *repo); err != nil {
			return err
		}
		if err := s.putWebhookID(ctx, *repo); err != nil {
			return err
		}
		return s.audit(ctx, repositoryRecord(contracts.EventRepositoryAdded, *repo, actor, ""))
	})
	if err != nil && repo.WebhookID != "" {
		return errors.Join(err, s.dropWebhook(context.WithoutCancel(ctx), conn, *repo))
	}
	return err
}

func (s *SourceControlService) putWebhookID(ctx context.Context, repo contracts.Repository) error {
	if repo.WebhookID == "" {
		return nil
	}
	id, err := s.rt.IDs.NewID()
	if err != nil {
		return err
	}
	return s.repo.PutExternalID(ctx, contracts.ExternalID{
		ID: id, TenantID: repo.TenantID, OwnerKind: contracts.OwnerRepository, OwnerID: repo.PublicID,
		System: repo.ConnectionID, Kind: contracts.ExternalWebhook, ExternalID: repo.WebhookID, CreatedAt: s.rt.Clock.Now(),
	})
}

func (s *SourceControlService) attachWebhook(ctx context.Context, conn contracts.Connection, repo *contracts.Repository) error {
	hookURL, err := s.webhookURL(conn)
	if err != nil {
		return err
	}
	secret, err := s.generateSecret()
	if err != nil {
		return err
	}
	ref, err := s.storeSecret(ctx, conn.TenantID, secretName(repo.PublicID, 1), secret)
	if err != nil {
		return fmt.Errorf("webhook secret store: %w", err)
	}
	target, err := s.target(ctx, conn)
	if err != nil {
		return err
	}
	adapter, err := s.provider(conn.Provider)
	if err != nil {
		return err
	}
	hctx, cancel := s.bounded(ctx, s.cfg.CommitTimeoutSeconds)
	defer cancel()
	hookID, err := adapter.CreateWebhook(hctx, target, contracts.HookSpec{Owner: repo.Owner, Repo: repo.Name, URL: hookURL, Secret: secret})
	repo.WebhookID, repo.WebhookSecretRef, repo.SecretGeneration = hookID, ref, 1
	return err
}

func secretName(repoPublicID string, generation int) string {
	return fmt.Sprintf("source-control/%s/webhook/%d", repoPublicID, generation)
}

func (s *SourceControlService) dropWebhook(ctx context.Context, conn contracts.Connection, repo contracts.Repository) error {
	if s.outbound() != nil || repo.WebhookID == "" {
		return nil
	}
	target, err := s.target(ctx, conn)
	adapter, aerr := s.provider(conn.Provider)
	if err != nil || aerr != nil {
		return errors.Join(err, aerr)
	}
	dctx, cancel := s.bounded(ctx, s.cfg.CommitTimeoutSeconds)
	defer cancel()
	return adapter.DeleteWebhook(dctx, target, contracts.HookSpec{Owner: repo.Owner, Repo: repo.Name, HookID: repo.WebhookID})
}

func (s *SourceControlService) GetRepository(ctx context.Context, ref contracts.Ref) (contracts.Repository, error) {
	var out contracts.Repository
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.GetRepository(ctx, ref.TenantID, ref.PublicID)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) ListRepositories(ctx context.Context, q contracts.ListQuery) ([]contracts.Repository, error) {
	var out []contracts.Repository
	err := s.observe(ctx, contracts.OpRead, func(ctx context.Context) error {
		return s.repo.RunTenant(ctx, q.TenantID, func(ctx context.Context) (e error) {
			out, e = s.repo.ListRepositories(ctx, q)
			return e
		})
	})
	return out, err
}

func (s *SourceControlService) DeleteRepository(ctx context.Context, ref contracts.Ref) error {
	return s.observe(ctx, contracts.OpDeleteRepository, func(ctx context.Context) error {
		var repo contracts.Repository
		err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
			var e error
			if repo, e = s.repo.LockRepository(ctx, ref.TenantID, ref.PublicID); e != nil {
				return e
			}
			return s.removeRepository(ctx, repo, ref)
		})
		if err != nil {
			return err
		}
		conn, err := s.loadConnection(ctx, repo.TenantID, repo.ConnectionID)
		if err != nil {
			return nil
		}
		return s.dropWebhook(context.WithoutCancel(ctx), conn, repo)
	})
}

func (s *SourceControlService) removeRepository(ctx context.Context, repo contracts.Repository, ref contracts.Ref) error {
	if err := checkVersion(repo.Version, ref.ExpectedVersion); err != nil {
		return err
	}
	from := repo.State
	state, err := s.machineStep(ctx, contracts.SpanMachinePrefix+"repository", from, contracts.RepositoryRemoved, machines.TransitionRepository)
	if err != nil {
		return err
	}
	repo.State, repo.Version, repo.UpdatedAt = state, repo.Version+1, s.rt.Clock.Now()
	if err = s.repo.UpdateRepository(ctx, repo); err != nil {
		return err
	}
	return s.audit(ctx, repositoryRecord(contracts.EventRepositoryChanged, repo, ref.Actor, from))
}

func (s *SourceControlService) RotateWebhookSecret(ctx context.Context, ref contracts.Ref) (out contracts.Repository, err error) {
	err = s.observe(ctx, contracts.OpRotateWebhook, func(ctx context.Context) error {
		repo, conn, e := s.repositoryAndConnection(ctx, ref)
		if e != nil {
			return e
		}
		if repo.WebhookID == "" {
			return instrument.Originate(contracts.ErrorType(contracts.ErrInvalid), fmt.Errorf("%w: repository has no webhook", contracts.ErrInvalid))
		}
		if e = checkVersion(repo.Version, ref.ExpectedVersion); e != nil {
			return e
		}
		next, e := s.pushNewSecret(ctx, conn, repo)
		if e != nil {
			return s.noteFailure(ctx, conn, e)
		}
		out, e = s.storeRotation(ctx, ref, next)
		return e
	})
	return out, err
}

func (s *SourceControlService) repositoryAndConnection(ctx context.Context, ref contracts.Ref) (repo contracts.Repository, conn contracts.Connection, err error) {
	err = s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		var e error
		if repo, e = s.repo.GetRepository(ctx, ref.TenantID, ref.PublicID); e != nil {
			return e
		}
		conn, e = s.lockUsable(ctx, ref.TenantID, repo.ConnectionID)
		return e
	})
	return repo, conn, err
}

func (s *SourceControlService) pushNewSecret(ctx context.Context, conn contracts.Connection, repo contracts.Repository) (contracts.Repository, error) {
	if err := s.outbound(); err != nil {
		return repo, err
	}
	secret, err := s.generateSecret()
	if err != nil {
		return repo, err
	}
	ref, err := s.storeSecret(ctx, conn.TenantID, secretName(repo.PublicID, repo.SecretGeneration+1), secret)
	if err != nil {
		return repo, fmt.Errorf("webhook secret store: %w", err)
	}
	target, err := s.target(ctx, conn)
	adapter, aerr := s.provider(conn.Provider)
	if err != nil || aerr != nil {
		return repo, errors.Join(err, aerr)
	}
	hctx, cancel := s.bounded(ctx, s.cfg.CommitTimeoutSeconds)
	defer cancel()
	hookURL, err := s.webhookURL(conn)
	if err != nil {
		return repo, err
	}
	if err = adapter.UpdateWebhook(hctx, target, contracts.HookSpec{Owner: repo.Owner, Repo: repo.Name, HookID: repo.WebhookID, URL: hookURL, Secret: secret}); err != nil {
		return repo, err
	}
	now := s.rt.Clock.Now()
	repo.PrevSecretRef, repo.WebhookSecretRef, repo.SecretRotatedAt, repo.SecretGeneration = repo.WebhookSecretRef, ref, &now, repo.SecretGeneration+1
	return repo, nil
}

func (s *SourceControlService) storeRotation(ctx context.Context, ref contracts.Ref, next contracts.Repository) (contracts.Repository, error) {
	var out contracts.Repository
	err := s.repo.RunTenant(ctx, ref.TenantID, func(ctx context.Context) error {
		current, err := s.repo.LockRepository(ctx, ref.TenantID, ref.PublicID)
		if err != nil {
			return err
		}
		if err = checkVersion(current.Version, ref.ExpectedVersion); err != nil {
			return err
		}
		current.PrevSecretRef, current.WebhookSecretRef, current.SecretRotatedAt = next.PrevSecretRef, next.WebhookSecretRef, next.SecretRotatedAt
		current.SecretGeneration, current.Version, current.UpdatedAt = next.SecretGeneration, current.Version+1, s.rt.Clock.Now()
		out = current
		if err = s.repo.UpdateRepository(ctx, current); err != nil {
			return err
		}
		return s.audit(ctx, repositoryRecord(contracts.EventWebhookRotated, current, ref.Actor, current.State))
	})
	return out, err
}
