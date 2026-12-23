/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROLLBACK REASONS SERVICE (V.3 role 07, API v2.0)

 1. Purpose: lists the standard plus tenant reasons and creates a tenant reason idempotently.
 2. Invariants:
    - Same code with the same label and category returns the existing reason (created=false); a different one is 409.
    - A repository without reason support fails closed with 503; zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (s *AutomatedRollbackService) reasonRepo() (ports.ReasonRepositoryPort, error) {
	repo, ok := s.deps.Repo.(ports.ReasonRepositoryPort)
	if !ok {
		return nil, instrument.Originate("unavailable", sharederrors.NewDownstreamUnavailableError("rollback reasons store is unavailable"))
	}
	return repo, nil
}

func (s *AutomatedRollbackService) ListReasons(ctx context.Context, tenantID string) ([]contracts.RollbackReason, error) {
	var out []contracts.RollbackReason
	err := wrapService(ctx, "list_reasons", func(ctx context.Context) error {
		repo, rErr := s.reasonRepo()
		if rErr != nil {
			return rErr
		}
		out, rErr = repo.ListReasons(ctx, tenantID)
		return rErr
	})
	return out, err
}

func findReason(all []contracts.RollbackReason, code string) (contracts.RollbackReason, bool) {
	for _, r := range all {
		if r.Code == code {
			return r, true
		}
	}
	return contracts.RollbackReason{}, false
}

func (s *AutomatedRollbackService) CreateReason(ctx context.Context, tenantID, actorID string, in contracts.RollbackReason) (contracts.RollbackReason, bool, error) {
	var out contracts.RollbackReason
	var created bool
	err := wrapService(ctx, "create_reason", func(ctx context.Context) error {
		reason, vErr := validateInput(ctx, in, contracts.ValidateRollbackReason)
		out = reason
		if vErr != nil {
			return vErr
		}
		var cErr error
		out, created, cErr = s.insertReason(ctx, tenantID, actorID, reason)
		return cErr
	})
	return out, created, err
}

func (s *AutomatedRollbackService) insertReason(ctx context.Context, tenantID, actorID string, reason contracts.RollbackReason) (contracts.RollbackReason, bool, error) {
	repo, err := s.reasonRepo()
	if err != nil {
		return reason, false, err
	}
	all, err := repo.ListReasons(ctx, tenantID)
	if err != nil {
		return reason, false, err
	}
	if existing, found := findReason(all, reason.Code); found {
		return existing, false, reasonConflict(existing, reason)
	}
	inserted, err := repo.CreateReason(ctx, tenantID, actorID, reason)
	return reason, inserted, err
}

func reasonConflict(existing, wanted contracts.RollbackReason) error {
	if existing == wanted {
		return nil
	}
	return instrument.Originate("conflict", sharederrors.NewConflictError(contracts.MsgReasonConflict))
}
