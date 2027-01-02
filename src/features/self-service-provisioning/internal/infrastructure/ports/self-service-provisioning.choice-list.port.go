/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT CHOICE LIST PORT

 1. Role:
    - Persistence of tenant choice lists.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
)

type ChoiceListPort interface {
	ListChoiceLists(ctx context.Context, tenantID string) ([]contracts.ChoiceList, error)
	SaveChoiceList(ctx context.Context, tenantID string, list contracts.ChoiceList) (contracts.ChoiceList, error)
}
