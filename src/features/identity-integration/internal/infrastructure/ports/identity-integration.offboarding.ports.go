/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OFFBOARDING PORTS (V.3 role 08)

 1. Role:
    - Ownership held by other features and persistence of offboarding records.
 2. Invariants:
    - Ownership is read and moved only through the owning feature; zero inline comments below header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
)

type OwnershipPort interface {
	Category() string
	Owned(ctx context.Context, tenantID string, owners []string) ([]contracts.OwnedAsset, error)
	Transfer(ctx context.Context, tenantID string, in contracts.OwnerTransfer) error
}

type OffboardingRepositoryPort interface {
	GetOffboarding(ctx context.Context, tenantID, userID string) (*contracts.Offboarding, error)
	SaveOffboarding(ctx context.Context, record contracts.Offboarding) (int64, bool, error)
	UpdateOffboarding(ctx context.Context, record contracts.Offboarding) (int64, bool, error)
	DueOffboardings(ctx context.Context) ([]contracts.Offboarding, error)
	GetMemberTitle(ctx context.Context, tenantID, userID string) (title, managerID string, err error)
}
