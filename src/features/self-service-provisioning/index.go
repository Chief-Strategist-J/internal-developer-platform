/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SELF-SERVICE PROVISIONING INDEX (V.3 role 13, X-05)

 1. Role:
    - Public feature entrypoint exporting Module metadata only.
 2. Invariants:
    - Zero internal services, ports, or DTOs exported outside the feature.
*/
package selfserviceprovisioning

import (
	"context"
	"time"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
)

type CloudAccess = contracts.CloudAccess

type CloudSessionBridge interface {
	CloudAccess(ctx context.Context, tenantID, connectionID string) (CloudAccess, error)
}

type RegisteredClusterSummary struct {
	ClusterID string
	ProjectID string
	Location  string
	Status    string
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ClusterCatalogBridgeProvider interface {
	GetRegisteredCluster(ctx context.Context, clusterID string) (*RegisteredClusterSummary, error)
	UnregisterCluster(ctx context.Context, clusterID string) error
}

type GCPCredentialStore interface {
	Store(ctx context.Context, tenantID, name, value string) (string, error)
	Resolve(ctx context.Context, tenantID, ref string) (string, error)
}

type ProvisioningBridgeProvider interface {
	CountTenantClusters(ctx context.Context, tenantID string) (int, error)
}
