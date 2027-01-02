/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRAPROJECT OWNERSHIP SERVICE

  - Member-owned records, exposed to offboarding through the module.
*/
package service

import (
	"context"

	"internal-developer-platform/src/shared/types"
)

func (s *InfrastructureAsCodeService) ListOwned(ctx context.Context, tenantID string, owners []string) ([]types.OwnedRecord, error) {
	return s.deps.ProgRepo.ListOwned(ctx, tenantID, owners)
}

func (s *InfrastructureAsCodeService) ReassignOwner(ctx context.Context, tenantID, id string, from []string, to string) error {
	return s.deps.ProgRepo.ReassignOwner(ctx, tenantID, id, from, to)
}
