/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC CONNECTOR PORTS (V.3 role 10, X-03)

 1. Role:
    - Consumer port for the secret a connection references (satisfied by a bridge) and the provider inventory contract.
 2. Invariants:
    - CloudInventoryPort has no adapter yet, so quotas and services answer unavailable.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type ConnectorSecretPort interface {
	ReadToken(ctx context.Context, tenantID, ref string) (string, error)
	RevokeToken(ctx context.Context, tenantID, ref string) error
}

type CloudInventoryPort interface {
	ListQuotas(ctx context.Context, conn contracts.CloudConnection, region string) ([]contracts.CloudQuotaItem, error)
	ListServices(ctx context.Context, conn contracts.CloudConnection) ([]contracts.CloudServiceItem, error)
}
