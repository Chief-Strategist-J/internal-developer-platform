/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SSP CLOUD DISCOVERY PORTS (SSP-12)

 1. Role:
    - Defines persistence and external cloud provider (AWS/GCP) discovery & control ports.
 2. Invariants:
    - Real PostgreSQL (RLS) and real HTTP endpoints via resilience.HTTPClient only; zero fakes.
    - Zero inline comments below header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
)

type CloudDiscoveryRepositoryPort interface {
	ListCloudResources(ctx context.Context, tenantID string, filter contracts.CloudResourceFilter) ([]contracts.CloudResource, error)
	GetCloudResource(ctx context.Context, tenantID, resourceID string) (contracts.CloudResource, []contracts.ResourceRelationship, contracts.ResourceTerraformLink, error)
	MarkCloudResourceDeleted(ctx context.Context, tenantID, resourceID string, version int64) error
	ListCloudResourceHistory(ctx context.Context, tenantID, resourceID string) ([]contracts.ResourceHistoryEntry, error)
	CreateCloudOperation(ctx context.Context, op contracts.CloudOperation) (contracts.CloudOperation, error)
	GetCloudOperation(ctx context.Context, tenantID, operationID string) (contracts.CloudOperation, error)
	UpsertClusterInfraLink(ctx context.Context, link contracts.ClusterInfrastructureLink, mode string) (contracts.ClusterInfrastructureLink, error)
	GetClusterInfraLink(ctx context.Context, tenantID, clusterID string) (contracts.ClusterInfrastructureLink, contracts.ClusterConnectionStatus, error)
	UpdateClusterReconnect(ctx context.Context, tenantID, clusterID string) error
}

type CloudAccessPort interface {
	CloudAccess(ctx context.Context, tenantID, connectionID string) (contracts.CloudAccess, error)
}

type CloudRegionPort interface {
	ListRegions(ctx context.Context, access contracts.CloudAccess) ([]contracts.CloudRegion, error)
}

type CloudProviderDiscoveryPort interface {
	ExecuteProviderAction(ctx context.Context, in contracts.ProviderActionInput) error
	FetchProviderMetrics(ctx context.Context, provider, resourceID, window string) ([]contracts.ResourceMetricSeries, error)
	FetchProviderInventory(ctx context.Context, provider, resourceType, connID, region string) ([]contracts.CloudResource, error)
}
