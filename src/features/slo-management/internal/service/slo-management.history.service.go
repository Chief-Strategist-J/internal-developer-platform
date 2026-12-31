/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT HISTORY SERVICE (V.3 role 06)

 1. Role:
    - Evaluation history and current error budget of one SLO.
 2. Invariants:
    - The SLO is looked up first, so another tenant gets not-found. Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
)

func (s *SLOManagementService) EvaluationHistory(ctx context.Context, tenantID, sloID, afterID string, limit int) ([]contracts.SLOEvaluation, error) {
	if _, err := s.GetSLODefinition(ctx, tenantID, sloID); err != nil {
		return nil, err
	}
	items, err := s.deps.Repo.ListEvaluationsBySLO(ctx, tenantID, sloID, afterID, limit)
	return items, mapPortErr(err)
}

func (s *SLOManagementService) ErrorBudget(ctx context.Context, tenantID, sloID string) (*contracts.SLOEvaluation, error) {
	if _, err := s.GetSLODefinition(ctx, tenantID, sloID); err != nil {
		return nil, err
	}
	latest, err := s.deps.Repo.GetLatestEvaluationBySLO(ctx, tenantID, sloID)
	return latest, mapPortErr(err)
}
