/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION PORTS (V.3 role 15)

 1. Role:
    - Read-only view of the cluster (cluster, network, volumes, workloads, events) and the two
    explicit create operations (namespace, persistent volume claim). Implemented by the
    kubernetes adapter; the service never sees client-go types.
 2. Invariants:
    - Every list method receives the namespaces the tenant may see and never widens them.
    - No secret or configmap value crosses this port.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type ClusterReadPort interface {
	Identity(ctx context.Context) (contracts.ClusterIdentity, error)
	Nodes(ctx context.Context) (contracts.ListPage[contracts.NodeInfo], error)
	TenantNamespaces(ctx context.Context, tenantID string) (contracts.ListPage[contracts.NamespaceInfo], error)
	Services(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.ServiceInfo], error)
	Ingresses(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.IngressInfo], error)
	NetworkPolicies(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.NetworkPolicyInfo], error)
	Claims(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.ClaimInfo], error)
	PersistentVolumes(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.PersistentVolumeInfo], error)
	StorageClasses(ctx context.Context) (contracts.ListPage[contracts.StorageClassInfo], error)
	Workloads(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.WorkloadInfo], error)
	Pods(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.PodInfo], error)
	Autoscalers(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.AutoscalerInfo], error)
	Events(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.EventInfo], error)
}

type ClusterWritePort interface {
	CreateNamespace(ctx context.Context, spec contracts.NamespaceCreateSpec, dryRun bool) error
	CreateClaim(ctx context.Context, req contracts.CreateClaimRequest, dryRun bool) error
}

type ClusterAuditPort interface {
	Record(ctx context.Context, entry contracts.ClusterAuditEntry)
}
