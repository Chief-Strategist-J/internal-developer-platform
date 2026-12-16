/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER OPERATIONS PORTS (V.3 role 10)

 1. Role:
    - Outbound port interfaces for Sections 3-10 live Kubernetes cluster operations and registered cluster catalog.
 2. Invariants:
    - Service layer interacts strictly through contracts types; client-go types stay inside adapters.
    - Secret values never leave the adapter on any read path. Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
)

type RegisteredClusterInfo struct {
	ClusterID string
	ProjectID string
	Location  string
	Status    string
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ClusterCatalogPort interface {
	GetRegisteredCluster(ctx context.Context, clusterID string) (*RegisteredClusterInfo, error)
	UnregisterCluster(ctx context.Context, clusterID string) error
}

type ClusterOpsPort interface {
	Connect(ctx context.Context, clusterID string) (contracts.ClusterConnectResult, error)
	Health(ctx context.Context, clusterID string) (contracts.ClusterHealthReport, error)
	Version(ctx context.Context, clusterID string) (contracts.ClusterVersionInfo, error)
	Capabilities(ctx context.Context, clusterID string) (contracts.ClusterCapabilities, error)
	AllNamespaces(ctx context.Context) (contracts.ListPage[contracts.NamespaceInfo], error)
	NodeDetail(ctx context.Context, nodeName string) (contracts.NodeDetailInfo, error)
	NodePods(ctx context.Context, nodeName string) (contracts.ListPage[contracts.PodInfo], error)
	NodeMetrics(ctx context.Context, nodeName string) (contracts.NodeMetricsInfo, error)
	NodeEvents(ctx context.Context, nodeName string) (contracts.ListPage[contracts.EventInfo], error)
	CordonNode(ctx context.Context, nodeName string, unschedulable bool) (contracts.NodeInfo, error)
	DrainNode(ctx context.Context, nodeName string, req contracts.DrainNodeRequest) (contracts.DrainNodeResult, error)
	GetNamespace(ctx context.Context, namespace string) (contracts.NamespaceInfo, error)
	UpdateNamespace(ctx context.Context, namespace string, req contracts.UpdateNamespaceRequest, ifMatch string) (contracts.NamespaceInfo, error)
	DeleteNamespace(ctx context.Context, namespace string) error
	NamespaceQuotas(ctx context.Context, namespace string) (contracts.ListPage[contracts.QuotaUsage], error)
	NamespaceLimits(ctx context.Context, namespace string) (contracts.ListPage[contracts.LimitRangeInfo], error)
	GetWorkload(ctx context.Context, kind, namespace, name string) (contracts.WorkloadDetail, error)
	CreateWorkload(ctx context.Context, req contracts.CreateClusterWorkloadRequest, dryRun bool) (contracts.WorkloadDetail, error)
	UpdateWorkload(ctx context.Context, kind, namespace, name string, req contracts.UpdateClusterWorkloadRequest) (contracts.WorkloadDetail, error)
	DeleteWorkload(ctx context.Context, kind, namespace, name string) error
	ScaleWorkload(ctx context.Context, kind, namespace, name string, replicas int32) (contracts.WorkloadStatusInfo, error)
	RestartWorkload(ctx context.Context, kind, namespace, name string) (contracts.WorkloadStatusInfo, error)
	WorkloadHistory(ctx context.Context, kind, namespace, name string) (contracts.ListPage[contracts.WorkloadRevision], error)
	WorkloadStatus(ctx context.Context, kind, namespace, name string) (contracts.WorkloadStatusInfo, error)
	RollbackWorkload(ctx context.Context, kind, namespace, name string, revision *int64) (contracts.WorkloadStatusInfo, error)
	GetPod(ctx context.Context, namespace, podName string) (contracts.PodDetailInfo, error)
	PodContainers(ctx context.Context, namespace, podName string) (contracts.ListPage[contracts.ContainerInfo], error)
	PodLogs(ctx context.Context, namespace, podName string, query contracts.PodLogsQuery) (contracts.PodLogsResponse, error)
	PodEvents(ctx context.Context, namespace, podName string) (contracts.ListPage[contracts.EventInfo], error)
	PodMetrics(ctx context.Context, namespace, podName string) (contracts.PodMetricsInfo, error)
	DeletePod(ctx context.Context, namespace, podName string) error
	GetService(ctx context.Context, namespace, name string) (contracts.ServiceInfo, error)
	CreateService(ctx context.Context, req contracts.CreateServiceRequest, dryRun bool) (contracts.ServiceInfo, error)
	UpdateService(ctx context.Context, namespace, name string, req contracts.UpdateServiceRequest) (contracts.ServiceInfo, error)
	DeleteService(ctx context.Context, namespace, name string) error
	GetIngress(ctx context.Context, namespace, name string) (contracts.IngressInfo, error)
	Endpoints(ctx context.Context, namespaces []string, serviceFilter string) (contracts.ListPage[contracts.EndpointInfo], error)
	GetClaim(ctx context.Context, namespace, name string) (contracts.ClaimInfo, error)
	DeleteClaim(ctx context.Context, namespace, name string) error
	ListConfigMaps(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.ConfigMapInfo], error)
	GetConfigMap(ctx context.Context, namespace, name string) (contracts.ConfigMapDetail, error)
	CreateConfigMap(ctx context.Context, req contracts.CreateConfigMapRequest, dryRun bool) (contracts.ConfigMapDetail, error)
	UpdateConfigMap(ctx context.Context, namespace, name string, req contracts.UpdateConfigMapRequest) (contracts.ConfigMapDetail, error)
	DeleteConfigMap(ctx context.Context, namespace, name string) error
	ListSecrets(ctx context.Context, namespaces []string) (contracts.ListPage[contracts.SecretMetadataInfo], error)
	GetSecret(ctx context.Context, namespace, name string) (contracts.SecretMetadataInfo, error)
	CreateOrUpdateSecret(ctx context.Context, req contracts.CreateSecretRequest, dryRun bool) (contracts.SecretMetadataInfo, bool, error)
}
