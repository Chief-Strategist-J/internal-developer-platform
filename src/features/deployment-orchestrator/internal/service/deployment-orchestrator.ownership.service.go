/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION OWNERSHIP SERVICE

  - Member-owned records, exposed to offboarding through the module.
*/
package service

import (
	"context"

	"internal-developer-platform/src/shared/types"
)

func (s *DeploymentOrchestratorService) ListOwned(ctx context.Context, tenantID string, owners []string) ([]types.OwnedRecord, error) {
	return s.repo.ListOwned(ctx, tenantID, owners)
}

func (s *DeploymentOrchestratorService) ReassignOwner(ctx context.Context, tenantID, id string, from []string, to string) error {
	return s.repo.ReassignOwner(ctx, tenantID, id, from, to)
}
