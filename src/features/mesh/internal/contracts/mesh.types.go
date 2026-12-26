/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh TYPES

  - Views returned by the mesh read model and the cluster facts they are built from.
  - A nil ratio or rate means the telemetry was not collected; numbers are never invented.
*/
package contracts

const (
	SpanPrefix            = "mesh"
	SpanKubernetes        = "mesh.kubernetes."
	SpanPrometheus        = "mesh.prometheus.query"
	AttrPeerService       = "peer.service"
	IntegrationKubernetes = "mesh-kubernetes"
	IntegrationPrometheus = "mesh-prometheus"
	FieldManager          = "idp-mesh"
	PathClusterID         = "clusterId"
	PathNamespace         = "namespace"
	PathID                = "id"
	QueryNamespace        = "namespace"
	QueryWindow           = "window"
	HealthHealthy         = "HEALTHY"
	HealthDegraded        = "DEGRADED"
	HealthUnhealthy       = "UNHEALTHY"
	SeverityError         = "ERROR"
	SeverityWarning       = "WARNING"
	ReasonNoPrometheus    = "no Prometheus URL is configured"
	ReasonNoSeries        = "Prometheus holds no istio_requests_total series for this window"
	PSAEnforceLabel       = "pod-security.kubernetes.io/enforce"
	ServiceVersionLabel   = "version"
	AppVersionLabel       = "app.kubernetes.io/version"
	PodTemplateHashLabel  = "pod-template-hash"
	OwnerReplicaSet       = "ReplicaSet"
	OwnerDeployment       = "Deployment"
	OwnerPod              = "Pod"
	ResourceVirtualSvc    = "virtualservices"
	ResourceDestRule      = "destinationrules"
	IstioGroup            = "networking.istio.io"
	IstioVersion          = "v1"
	LogEventMeshAudit     = "mesh.enrollment.audit"
	ActionEnroll          = "mesh.namespace.enroll"
	ActionUnenroll        = "mesh.namespace.unenroll"
	RuleProtected         = "MESH-PROTECTED-NAMESPACE"
	RuleApproval          = "MESH-APPROVAL-REQUIRED"
	RuleConfirm           = "MESH-CONFIRMATION"
)

type Scope struct {
	TenantID  string
	ActorID   string
	ClusterID string
	Platform  bool
}

type Telemetry struct {
	Collected     bool   `json:"collected"`
	Reason        string `json:"reason,omitempty"`
	WindowSeconds int    `json:"windowSeconds,omitempty"`
}

type Component struct {
	Name          string `json:"name"`
	Role          string `json:"role"`
	Image         string `json:"image"`
	Version       string `json:"version"`
	Replicas      int32  `json:"replicas"`
	ReadyReplicas int32  `json:"readyReplicas"`
}

type Status struct {
	Installed  bool        `json:"installed"`
	Healthy    bool        `json:"healthy"`
	Components []Component `json:"components"`
}

type ProxyVersion struct {
	Version string `json:"version"`
	Count   int    `json:"count"`
}

type Version struct {
	ControlPlane string         `json:"controlPlane"`
	Proxies      []ProxyVersion `json:"proxies"`
}

type Capabilities struct {
	Installed          bool   `json:"installed"`
	IngressGateway     bool   `json:"ingressGateway"`
	TelemetryCollected bool   `json:"telemetryCollected"`
	CanEnroll          bool   `json:"canEnroll"`
	EnrollBlockedBy    string `json:"enrollBlockedBy,omitempty"`
}

type Namespace struct {
	Name            string `json:"name"`
	Enrolled        bool   `json:"enrolled"`
	Protected       bool   `json:"protected"`
	PodSecurity     string `json:"podSecurityEnforce,omitempty"`
	Pods            int    `json:"pods"`
	SidecarPods     int    `json:"sidecarPods"`
	RestartRequired int    `json:"restartRequiredPods"`
}

type Workload struct {
	Namespace   string `json:"namespace"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Version     string `json:"version,omitempty"`
	Pods        int    `json:"pods"`
	ReadyPods   int    `json:"readyPods"`
	SidecarPods int    `json:"sidecarPods"`
}

type ServicePort struct {
	Name       string `json:"name,omitempty"`
	Port       int32  `json:"port"`
	Protocol   string `json:"protocol"`
	TargetPort string `json:"targetPort,omitempty"`
}

type Service struct {
	ID              string            `json:"id"`
	Namespace       string            `json:"namespace"`
	Name            string            `json:"name"`
	Type            string            `json:"type"`
	ClusterIP       string            `json:"clusterIp,omitempty"`
	Ports           []ServicePort     `json:"ports"`
	Selector        map[string]string `json:"selector,omitempty"`
	Enrolled        bool              `json:"enrolled"`
	ResourceVersion string            `json:"resourceVersion"`
}

type ServiceVersion struct {
	Version     string   `json:"version"`
	Pods        int      `json:"pods"`
	ReadyPods   int      `json:"readyPods"`
	SidecarPods int      `json:"sidecarPods"`
	Subsets     []string `json:"subsets"`
}

type Endpoint struct {
	Address string `json:"address"`
	Pod     string `json:"pod,omitempty"`
	Node    string `json:"node,omitempty"`
	Ready   bool   `json:"ready"`
}

type Peer struct {
	ID                string   `json:"id,omitempty"`
	Namespace         string   `json:"namespace"`
	Name              string   `json:"name"`
	RequestsPerSecond float64  `json:"requestsPerSecond"`
	ErrorRatio        *float64 `json:"errorRatio,omitempty"`
}

type PeerList struct {
	Telemetry Telemetry `json:"telemetry"`
	Items     []Peer    `json:"items"`
}

type Traffic struct {
	Telemetry         Telemetry          `json:"telemetry"`
	RequestsPerSecond *float64           `json:"requestsPerSecond,omitempty"`
	ErrorRatio        *float64           `json:"errorRatio,omitempty"`
	ByResponseCode    map[string]float64 `json:"requestsPerSecondByResponseCode"`
}

type Health struct {
	Status         string    `json:"status"`
	ReadyEndpoints int       `json:"readyEndpoints"`
	Endpoints      int       `json:"endpoints"`
	SidecarPods    int       `json:"sidecarPods"`
	Pods           int       `json:"pods"`
	ErrorRatio     *float64  `json:"errorRatio,omitempty"`
	Telemetry      Telemetry `json:"telemetry"`
}

type Route struct {
	Kind      string         `json:"kind"`
	Namespace string         `json:"namespace"`
	Name      string         `json:"name"`
	Spec      map[string]any `json:"spec" x-untrusted-content:"true"`
}

type Node struct {
	ID        string `json:"id"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

type Edge struct {
	SourceNamespace   string   `json:"sourceNamespace"`
	SourceWorkload    string   `json:"sourceWorkload"`
	TargetID          string   `json:"targetId"`
	RequestsPerSecond float64  `json:"requestsPerSecond"`
	ErrorRatio        *float64 `json:"errorRatio,omitempty"`
}

type Topology struct {
	Telemetry Telemetry `json:"telemetry"`
	Nodes     []Node    `json:"nodes"`
	Edges     []Edge    `json:"edges"`
}

type Overview struct {
	Installed          bool   `json:"installed"`
	Version            string `json:"version,omitempty"`
	Namespaces         int    `json:"namespaces"`
	EnrolledNamespaces int    `json:"enrolledNamespaces"`
	Workloads          int    `json:"workloads"`
	Services           int    `json:"services"`
	Pods               int    `json:"pods"`
	SidecarPods        int    `json:"sidecarPods"`
	Truncated          bool   `json:"truncated"`
}

type Finding struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

type Validation struct {
	Valid    bool      `json:"valid"`
	Findings []Finding `json:"findings"`
}

type Enrollment struct {
	Namespace Namespace `json:"namespace"`
}

type EnrollCommand struct {
	ConfirmNamespace string `json:"confirmNamespace"`
}

type AuditEntry struct {
	Action    string
	TenantID  string
	ActorID   string
	ClusterID string
	Namespace string
}
