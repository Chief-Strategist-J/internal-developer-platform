/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT PATCH SERVICE (V.3 role 06)

 1. Role:
    - Changes the objective, window and description of one SLO; identity and service are fixed.
 2. Invariants:
    - The expected version must match; a retired SLO is not editable; the lifecycle event is written with the row.
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (s *SLOManagementService) PatchSLODefinition(ctx context.Context, tenantID, sloID string, expected int64, patch contracts.SLOSpecPatch) (*contracts.SLODefinition, error) {
	slo, err := s.deps.Repo.GetSLODefinitionByID(ctx, tenantID, sloID)
	if err != nil {
		return nil, mapPortErr(err)
	}
	if err := checkExpectedVersion(slo.Version, expected); err != nil {
		return nil, err
	}
	if slo.Status == contracts.SLOStatusRetired {
		return nil, instrument.FromExternal(contracts.NewDomainError(contracts.DomainErrRuleViolated, "SLO-PATCH-01", "a retired SLO cannot be changed"))
	}
	next := patchedSLO(*slo, patch)
	if err := s.validateSLOInRole(ctx, next); err != nil {
		return nil, err
	}
	next.Version, next.UpdatedAt = expected+1, s.deps.Clock.NowUTC()
	evt, err := s.buildLifecycleOutbox(next, next.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if err := s.deps.Repo.UpdateSLOSpecWithOutbox(ctx, next, expected, evt); err != nil {
		return nil, mapPortErr(err)
	}
	return &next, nil
}

func patchedSLO(next contracts.SLODefinition, patch contracts.SLOSpecPatch) contracts.SLODefinition {
	if patch.TargetPpm != nil {
		next.TargetPpm = *patch.TargetPpm
	}
	if patch.WindowDays != nil {
		next.WindowDays = *patch.WindowDays
	}
	if patch.Description != nil {
		next.Description = *patch.Description
	}
	return next
}
