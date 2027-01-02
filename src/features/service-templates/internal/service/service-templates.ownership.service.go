/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TEMPLATE OWNERSHIP SERVICE

  - Member-owned records, exposed to offboarding through the module.
*/
package service

import (
	"context"

	"internal-developer-platform/src/shared/types"
)

func (s *ServiceTemplatesService) ListOwned(ctx context.Context, tenantID string, owners []string) ([]types.OwnedRecord, error) {
	return s.deps.Repo.ListOwned(ctx, tenantID, owners)
}

func (s *ServiceTemplatesService) ReassignOwner(ctx context.Context, tenantID, id string, from []string, to string) error {
	return s.deps.Repo.ReassignOwner(ctx, tenantID, id, from, to)
}
