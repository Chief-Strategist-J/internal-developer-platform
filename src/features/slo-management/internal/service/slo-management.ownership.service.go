/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO OWNERSHIP SERVICE

  - Member-owned records, exposed to offboarding through the module.
*/
package service

import (
	"context"

	"internal-developer-platform/src/shared/types"
)

func (s *SLOManagementService) ListOwned(ctx context.Context, tenantID string, owners []string) ([]types.OwnedRecord, error) {
	return s.deps.Repo.ListOwned(ctx, tenantID, owners)
}

func (s *SLOManagementService) ReassignOwner(ctx context.Context, tenantID, id string, from []string, to string) error {
	return s.deps.Repo.ReassignOwner(ctx, tenantID, id, from, to)
}
