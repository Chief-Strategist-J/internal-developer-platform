/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ROUTING TO MESH BRIDGE (X-03)

  - Field mapping only.
*/
package bridges

import (
	"context"

	"internal-developer-platform/src/features/routing"
)

type meshEndpointProvider interface {
	ReadyEndpoints(ctx context.Context, clusterID, namespace, service, subset string) (int, error)
	CheckNamespace(ctx context.Context, tenantID, clusterID, namespace string) error
}

type routingMeshServices struct {
	provider meshEndpointProvider
}

func NewRoutingMeshServices(provider meshEndpointProvider) routing.MeshServices {
	return routingMeshServices{provider: provider}
}

func (b routingMeshServices) ReadyEndpoints(ctx context.Context, ref routing.ServiceRef) (int, error) {
	return b.provider.ReadyEndpoints(ctx, ref.ClusterID, ref.Namespace, ref.Host, ref.Subset)
}

func (b routingMeshServices) NamespaceAccess(ctx context.Context, ref routing.ServiceRef) error {
	return b.provider.CheckNamespace(ctx, ref.TenantID, ref.ClusterID, ref.Namespace)
}
