/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL CHANGES SERVICE (V.3 role 06, H-81, I-43, I-91)

 1. Role:
    - The deploy-writes-to-Git path: resolve the repository, pick direct or pull-request mode from the branch policy, write idempotently, record the outcome.
 2. Invariants:
    - There is no force push and no direct write to a protected branch. A moved base fails as a stale base; the service and the caller never retry or rebase.
    - The vendor call is reserved in the operation ledger (<parent>:v:<integration>:1) with a parameters digest before it is sent; reuse with other parameters is rejected.
    - An unknown outcome is resolved by looking the change up by its ledger key, never by writing again.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

type changeContext struct {
	repo contracts.Repository
	conn contracts.Connection
	mode string
}

func (s *SourceControlService) resolveRepository(ctx context.Context, cmd contracts.ChangeCommand) (repo contracts.Repository, conn contracts.Connection, err error) {
	err = s.repo.RunTenant(ctx, cmd.TenantID, func(ctx context.Context) error {
		var e error
		if repo, e = s.findTarget(ctx, cmd); e != nil {
			return e
		}
		conn, e = s.repo.GetConnection(ctx, cmd.TenantID, repo.ConnectionID)
		return e
	})
	return repo, conn, err
}

func (s *SourceControlService) findTarget(ctx context.Context, cmd contracts.ChangeCommand) (contracts.Repository, error) {
	if cmd.RepositoryID != "" {
		repo, err := s.repo.GetRepository(ctx, cmd.TenantID, cmd.RepositoryID)
		return repo, notRegistered(err)
	}
	rows, err := s.repo.ListRepositories(ctx, contracts.ListQuery{TenantID: cmd.TenantID, ServiceRef: cmd.ServiceRef, Limit: 1})
	if err != nil || len(rows) == 0 || cmd.ServiceRef == "" {
		return contracts.Repository{}, errors.Join(contracts.ErrRepoNotRegistered, err)
	}
	return rows[0], nil
}

func notRegistered(err error) error {
	if errors.Is(err, contracts.ErrNotFound) {
		return contracts.ErrRepoNotRegistered
	}
	return err
}

func (s *SourceControlService) changePlan(repo contracts.Repository, conn contracts.Connection, cmd contracts.ChangeCommand) (contracts.ChangeRequest, string, error) {
	if !conn.Usable() || repo.State != contracts.RepositoryActive {
		return contracts.ChangeRequest{}, "", contracts.ErrConnectionInactive
	}
	if !repo.AllowsPurpose(contracts.PurposeWriteBranch) {
		return contracts.ChangeRequest{}, "", contracts.ErrInsufficientScope
	}
	mode, err := rules.ChooseMode(repo, s.cfg.ProtectedBranches, cmd.TargetBranch)
	if err != nil {
		return contracts.ChangeRequest{}, "", err
	}
	digest := rules.ParamsDigest(repo.PublicID, cmd.TargetBranch, cmd.Path, cmd.Content, cmd.Message, mode)
	req := contracts.ChangeRequest{
		Owner: repo.Owner, Repo: repo.Name, BaseBranch: cmd.TargetBranch, Branch: cmd.TargetBranch, Path: cmd.Path,
		Content: cmd.Content, Message: cmd.Message, Title: cmd.Message, Direct: mode == rules.ModeDirect,
	}
	return req, digest, nil
}

func (s *SourceControlService) CommitChange(ctx context.Context, cmd contracts.ChangeCommand) (contracts.ChangeOutcome, error) {
	var out contracts.ChangeOutcome
	err := s.observe(ctx, contracts.OpCommitChange, func(ctx context.Context) error {
		if err := s.decide(ctx, contracts.SpanSchema, cmd.Normalize); err != nil {
			return err
		}
		repo, conn, err := s.resolveRepository(ctx, cmd)
		if err != nil {
			return err
		}
		req, digest, err := s.changePlan(repo, conn, cmd)
		if err != nil {
			return err
		}
		if out, err = s.writeChange(ctx, changeContext{repo: repo, conn: conn}, cmd, req, digest); err != nil {
			return s.noteFailure(ctx, conn, err)
		}
		return nil
	})
	return out, err
}

func (s *SourceControlService) writeChange(ctx context.Context, c changeContext, cmd contracts.ChangeCommand, req contracts.ChangeRequest, digest string) (contracts.ChangeOutcome, error) {
	integration := contracts.FeatureName + "-" + c.conn.Provider
	op, err := s.newOperation(cmd.TenantID, cmd.IdempotencyKey, integration, digest)
	if err != nil {
		return contracts.ChangeOutcome{}, err
	}
	if op, err = s.reserve(ctx, cmd.TenantID, op); err != nil {
		return contracts.ChangeOutcome{}, err
	}
	if op.State == contracts.OperationDone {
		return contracts.ChangeOutcome{Branch: op.Branch, CommitSHA: op.CommitSHA, URL: op.ResultURL, Direct: op.Direct, Replayed: true}, nil
	}
	req.IdempotencyKey = op.Key
	if !req.Direct {
		req.Branch = rules.ChangeBranch(s.cfg.ChangeBranchPrefix, rules.ParamsDigest(op.Key))
	}
	result, err := s.sendChange(ctx, c.conn, req)
	if err != nil {
		return contracts.ChangeOutcome{}, err
	}
	return s.completeChange(ctx, c, op, result, cmd.Actor)
}

func (s *SourceControlService) sendChange(ctx context.Context, conn contracts.Connection, req contracts.ChangeRequest) (contracts.ChangeResult, error) {
	if err := s.outbound(); err != nil {
		return contracts.ChangeResult{}, err
	}
	target, err := s.target(ctx, conn)
	if err != nil {
		return contracts.ChangeResult{}, err
	}
	adapter, err := s.provider(conn.Provider)
	if err != nil {
		return contracts.ChangeResult{}, err
	}
	cctx, cancel := s.bounded(ctx, s.cfg.CommitTimeoutSeconds)
	defer cancel()
	if found, ok, lerr := adapter.LookupChange(cctx, target, req); lerr != nil || ok {
		return found, lerr
	}
	result, err := adapter.CommitChange(cctx, target, req)
	if !errors.Is(err, contracts.ErrOutcomeUnknown) {
		return result, err
	}
	found, ok, lerr := adapter.LookupChange(cctx, target, req)
	if lerr != nil || !ok {
		return contracts.ChangeResult{}, errors.Join(err, lerr)
	}
	return found, nil
}

func (s *SourceControlService) completeChange(ctx context.Context, c changeContext, op contracts.Operation, result contracts.ChangeResult, actor string) (contracts.ChangeOutcome, error) {
	op.State, op.Branch, op.CommitSHA, op.ResultURL, op.Direct, op.UpdatedAt = contracts.OperationDone, result.Branch, result.CommitSHA, result.URL, result.Direct, s.rt.Clock.Now()
	err := s.repo.RunTenant(ctx, c.repo.TenantID, func(ctx context.Context) error {
		if err := s.repo.CompleteOperation(ctx, op); err != nil {
			return err
		}
		return s.audit(ctx, auditRecord{eventType: contracts.EventChangeOpened, tenantID: c.repo.TenantID, aggregateType: contracts.AggregateChange, aggregateID: op.ID,
			payload: contracts.AuditPayload{Actor: actor, Resource: c.repo.PublicID, Repository: c.repo.FullName(), CommitSHA: result.CommitSHA, ChangeURL: result.URL}})
	})
	return contracts.ChangeOutcome{Branch: result.Branch, CommitSHA: result.CommitSHA, URL: result.URL, Direct: result.Direct}, err
}
