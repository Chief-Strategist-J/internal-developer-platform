/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh CLUSTER PORT

  - Reads cluster and Istio objects; the only write is a namespace label patch.
*/
package ports

import "context"

type ClusterNamespace struct {
	Name   string
	Labels map[string]string
}

type ClusterPod struct {
	Namespace string
	Name      string
	OwnerKind string
	OwnerName string
	Labels    map[string]string
	Ready     bool
	Sidecar   string
}

type ClusterService struct {
	Namespace       string
	Name            string
	Type            string
	ClusterIP       string
	ResourceVersion string
	Selector        map[string]string
	Ports           []ClusterPort
}

type ClusterPort struct {
	Name       string
	Protocol   string
	TargetPort string
	Port       int32
}

type ClusterEndpoint struct {
	Address string
	Pod     string
	Node    string
	Ready   bool
}

type ClusterDeployment struct {
	Name     string
	Image    string
	Replicas int32
	Ready    int32
}

type ClusterObject struct {
	Namespace string
	Name      string
	Spec      map[string]any
}

type ListResult[T any] struct {
	Items     []T
	Truncated bool
}

type MeshClusterPort interface {
	Deployments(ctx context.Context, namespace, selector string) ([]ClusterDeployment, error)
	Namespaces(ctx context.Context) (ListResult[ClusterNamespace], error)
	Namespace(ctx context.Context, name string) (ClusterNamespace, error)
	Pods(ctx context.Context, namespace string) (ListResult[ClusterPod], error)
	Services(ctx context.Context, namespace string) (ListResult[ClusterService], error)
	Service(ctx context.Context, namespace, name string) (ClusterService, error)
	Endpoints(ctx context.Context, namespace, service string) ([]ClusterEndpoint, error)
	IstioObjects(ctx context.Context, resource, namespace string) ([]ClusterObject, error)
	LabelNamespace(ctx context.Context, name string, labels map[string]*string) error
}
