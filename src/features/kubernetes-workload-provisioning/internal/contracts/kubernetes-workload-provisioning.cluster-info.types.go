package contracts

import (
	"regexp"
	"time"
)

const (
	EventTypeWarning       = "Warning"
	PhasePending           = "Pending"
	DefaultDenyPolicyTypes = 2
	ResolveByRunID         = "deploy-run-annotation"
	ResolveByService       = "service-label"
	SpanClusterInfoPrefix  = "cluster_info."
	LogEventClusterInfo    = "cluster_info"
	RedactedPlaceholder    = "[redacted]"
	ReasonOK               = "ok"
	ReasonNamespaceHidden  = "namespace_not_visible"
	ReasonClusterError     = "cluster_unreachable"
	ReasonKillSwitch       = "kill_switch"
	AuditActionCreateNS    = "cluster.namespace.create"
	AuditActionCreatePVC   = "cluster.pvc.create"
	CachePartitionOverview = "overview"
	CachePartitionNodes    = "nodes"
	CachePartitionNS       = "namespaces"
	CachePartitionServices = "network.services"
	CachePartitionIngress  = "network.ingresses"
	CachePartitionPolicies = "network.policies"
	CachePartitionPVC      = "volumes.claims"
	CachePartitionPV       = "volumes.persistent-volumes"
	CachePartitionSC       = "volumes.storage-classes"
	CachePartitionWork     = "workloads"
	CachePartitionPods     = "pods"
	CachePartitionHPA      = "autoscalers"
	CachePartitionEvents   = "events"
	CachePartitionIdentity = "identity"
	CacheScopeGlobal       = "~"
	RuleNamespaceCap       = "CI-NS-CAP"
	MsgNamespaceReserved   = "namespace name is reserved"
	LabelNodeZone          = "topology.kubernetes.io/zone"
	LabelNodeRegion        = "topology.kubernetes.io/region"
	LabelNodeRolePrefix    = "node-role.kubernetes.io/"
	LabelServiceName       = "kubernetes.io/service-name"
	AnnotationDefaultClass = "storageclass.kubernetes.io/is-default-class"
	LabelManagedBy         = "app.kubernetes.io/managed-by"
	ManagedByValue         = "internal-developer-platform"
	CommitAnnotation       = "idp.platform/commit-sha"
	MaxLabelsShown         = 20
	ServiceDNSSuffix       = "svc"
	WorkloadKindDeployment = "Deployment"
	WorkloadKindStateful   = "StatefulSet"
	WorkloadKindDaemon     = "DaemonSet"
	WorkloadKindJob        = "Job"
	WorkloadKindCronJob    = "CronJob"
	PolicyTypeIngress      = "Ingress"
	PolicyTypeEgress       = "Egress"
	StorageResource        = "storage"
	ProviderMarkerGKE      = "-gke"
	ProviderMarkerEKS      = "-eks"
	ProviderMarkerAKS      = "-aks"
	ProviderMarkerK3s      = "+k3s"
	ProviderNameGKE        = "gke"
	ProviderNameEKS        = "eks"
	ProviderNameAKS        = "aks"
	ProviderNameK3s        = "k3s"
	ProviderNameUnknown    = "unknown"
)

const (
	HeaderIfNoneMatch = "If-None-Match"
	QueryNamespace    = "namespace"
	QueryKind         = "kind"
	QueryRunID        = "runId"
	QueryService      = "service"
	QueryDryRun       = "dryRun"
	ETagHexLen        = 16
	DNSLabelMaxLen    = 63
	BytesPerGi        = int64(1) << 30
)

var DNSLabelPattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

var KnownWorkloadKinds = []string{WorkloadKindDeployment, WorkloadKindStateful, WorkloadKindDaemon, WorkloadKindJob, WorkloadKindCronJob}

var EventRedactionPattern = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://[^\s/@]*@\S*|[\w.-]*(?:password|passwd|pwd|token|secret|api[-_]?key|access[-_]?key|private[-_]?key|credentials?|authorization)[\w.-]*["']?\s*[=:]\s*(?:(?:bearer|basic)\s+)?(?:"[^"]*"|'[^']*'|\S+)|bearer\s+\S+`)

type ClusterQuotaPreset struct {
	CPU                   string
	Memory                string
	Pods                  string
	PersistentVolumeClaim string
	RequestsStorage       string
	LoadBalancers         string
	EphemeralStorage      string
}

type ClusterInfoParams struct {
	Enabled             bool
	Timeout             time.Duration
	MaxItems            int
	CacheTTL            time.Duration
	CacheMaxEntries     int
	EventMessageMaxLen  int
	LabelValueMaxLen    int
	TenantLabelKey      string
	LegacyTenantLabel   string
	DefaultQuotaPreset  string
	MaxNamespaces       int
	ListConcurrency     int
	PartialCacheTTL     time.Duration
	EventMaxPages       int
	AppNameLabelKey     string
	DeployRunAnnotation string
	QuotaName           string
	PVCMaxGi            int
	AccessModes         []string
	ProtectedPrefixes   []string
	ProtectedNames      []string
	PodExecEnabled      bool
	QuotaPresets        map[string]ClusterQuotaPreset
}

type ClusterIdentity struct {
	Name          string `json:"name"`
	ServerVersion string `json:"serverVersion"`
	Platform      string `json:"platform"`
	Provider      string `json:"provider"`
	Reachable     bool   `json:"reachable"`
}

type ClusterHealth struct {
	NodesReady      int            `json:"nodesReady"`
	NodesNotReady   int            `json:"nodesNotReady"`
	PodsByPhase     map[string]int `json:"podsByPhase"`
	WarningEvents   int            `json:"warningEvents"`
	NamespacesShown int            `json:"namespacesShown"`
}

type ClusterOverview struct {
	Identity ClusterIdentity `json:"identity"`
	Health   ClusterHealth   `json:"health"`
	Partial  bool            `json:"partial"`
}

type ResourceAmounts struct {
	CPUMillis             int64 `json:"cpuMillis"`
	MemoryBytes           int64 `json:"memoryBytes"`
	Pods                  int64 `json:"pods"`
	EphemeralStorageBytes int64 `json:"ephemeralStorageBytes"`
}

type NodeCondition struct {
	Type   string `json:"type"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type NodeTaint struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Effect string `json:"effect"`
}

type NodeInfo struct {
	Name           string          `json:"name"`
	Roles          []string        `json:"roles"`
	Ready          bool            `json:"ready"`
	Schedulable    bool            `json:"schedulable"`
	Conditions     []NodeCondition `json:"conditions"`
	KubeletVersion string          `json:"kubeletVersion"`
	OS             string          `json:"os"`
	Architecture   string          `json:"architecture"`
	Zone           string          `json:"zone"`
	Region         string          `json:"region"`
	Capacity       ResourceAmounts `json:"capacity"`
	Allocatable    ResourceAmounts `json:"allocatable"`
	Taints         []NodeTaint     `json:"taints"`
}

type QuotaUsage struct {
	Name     string `json:"name"`
	Resource string `json:"resource"`
	Hard     string `json:"hard"`
	Used     string `json:"used"`
}

type LimitRangeItem struct {
	Type           string            `json:"type"`
	Max            map[string]string `json:"max"`
	Min            map[string]string `json:"min"`
	Default        map[string]string `json:"default"`
	DefaultRequest map[string]string `json:"defaultRequest"`
}

type LimitRangeInfo struct {
	Name   string           `json:"name"`
	Limits []LimitRangeItem `json:"limits"`
}

type NamespaceInfo struct {
	// ResourceVersion is sent only as the ETag that If-Match is checked against.
	ResourceVersion string `json:"-"`

	Name        string            `json:"name"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels"`
	Quotas      []QuotaUsage      `json:"quotas"`
	LimitRanges []LimitRangeInfo  `json:"limitRanges"`
	CreatedAt   time.Time         `json:"createdAt"`
}

type ServicePortInfo struct {
	Name       string `json:"name"`
	Port       int32  `json:"port"`
	TargetPort string `json:"targetPort"`
	Protocol   string `json:"protocol"`
	NodePort   int32  `json:"nodePort"`
}

type ServiceInfo struct {
	Namespace           string            `json:"namespace"`
	Name                string            `json:"name"`
	Type                string            `json:"type"`
	ClusterIP           string            `json:"clusterIp"`
	ExternalIPs         []string          `json:"externalIps"`
	LoadBalancerIngress []string          `json:"loadBalancerIngress"`
	Ports               []ServicePortInfo `json:"ports"`
	Selector            map[string]string `json:"selector"`
	EndpointsReady      int               `json:"endpointsReady"`
	EndpointsNotReady   int               `json:"endpointsNotReady"`
	DNSName             string            `json:"dnsName"`
}

type IngressRuleInfo struct {
	Host     string `json:"host"`
	Path     string `json:"path"`
	PathType string `json:"pathType"`
	Service  string `json:"service"`
	Port     string `json:"port"`
}

type IngressTLSInfo struct {
	Hosts      []string `json:"hosts"`
	SecretName string   `json:"secretName"`
}

type IngressInfo struct {
	Namespace string            `json:"namespace"`
	Name      string            `json:"name"`
	Class     string            `json:"class"`
	Address   []string          `json:"address"`
	Rules     []IngressRuleInfo `json:"rules"`
	TLS       []IngressTLSInfo  `json:"tls"`
	URLs      []string          `json:"urls"`
}

type NetworkPolicyInfo struct {
	Namespace      string            `json:"namespace"`
	Name           string            `json:"name"`
	PodSelector    map[string]string `json:"podSelector"`
	PolicyTypes    []string          `json:"policyTypes"`
	SelectsAllPods bool              `json:"selectsAllPods"`
	IngressRules   int               `json:"ingressRules"`
	EgressRules    int               `json:"egressRules"`
}

type NamespaceIsolation struct {
	Namespace          string `json:"namespace"`
	DefaultDenyIngress bool   `json:"defaultDenyIngress"`
	DefaultDenyEgress  bool   `json:"defaultDenyEgress"`
}

type NetworkPolicyReport struct {
	Policies   []NetworkPolicyInfo  `json:"policies"`
	Namespaces []NamespaceIsolation `json:"namespaces"`
}

type ClaimInfo struct {
	Namespace    string    `json:"namespace"`
	Name         string    `json:"name"`
	Phase        string    `json:"phase"`
	Requested    string    `json:"requested"`
	Capacity     string    `json:"capacity"`
	AccessModes  []string  `json:"accessModes"`
	StorageClass string    `json:"storageClass"`
	VolumeName   string    `json:"volumeName"`
	VolumeMode   string    `json:"volumeMode"`
	UsedByPods   []string  `json:"usedByPods"`
	CreatedAt    time.Time `json:"createdAt"`
}

type PersistentVolumeInfo struct {
	Name           string   `json:"name"`
	Capacity       string   `json:"capacity"`
	AccessModes    []string `json:"accessModes"`
	ReclaimPolicy  string   `json:"reclaimPolicy"`
	Phase          string   `json:"phase"`
	ClaimNamespace string   `json:"claimNamespace"`
	ClaimName      string   `json:"claimName"`
	StorageClass   string   `json:"storageClass"`
	SourceType     string   `json:"sourceType"`
	VolumeMode     string   `json:"volumeMode"`
}

type StorageClassInfo struct {
	Name                 string `json:"name"`
	Provisioner          string `json:"provisioner"`
	ReclaimPolicy        string `json:"reclaimPolicy"`
	VolumeBindingMode    string `json:"volumeBindingMode"`
	AllowVolumeExpansion bool   `json:"allowVolumeExpansion"`
	IsDefault            bool   `json:"isDefault"`
}

type MountedVolume struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type WorkloadInfo struct {
	Kind        string            `json:"kind"`
	Namespace   string            `json:"namespace"`
	Name        string            `json:"name"`
	Desired     int32             `json:"desired"`
	Ready       int32             `json:"ready"`
	Images      []string          `json:"images"`
	Volumes     []MountedVolume   `json:"volumes"`
	Labels      map[string]string `json:"labels"`
	DeployRunID string            `json:"deployRunId"`
	CommitSHA   string            `json:"commitSha"`
	CreatedAt   time.Time         `json:"createdAt"`
}

type PodInfo struct {
	Namespace             string            `json:"namespace"`
	Name                  string            `json:"name"`
	Phase                 string            `json:"phase"`
	Node                  string            `json:"node"`
	Ready                 bool              `json:"ready"`
	Restarts              int32             `json:"restarts"`
	Images                []string          `json:"images"`
	LastTerminationReason string            `json:"lastTerminationReason"`
	Requests              map[string]string `json:"requests"`
	Limits                map[string]string `json:"limits"`
	Owner                 string            `json:"owner"`
}

type AutoscalerInfo struct {
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	TargetKind      string `json:"targetKind"`
	TargetName      string `json:"targetName"`
	MinReplicas     int32  `json:"minReplicas"`
	MaxReplicas     int32  `json:"maxReplicas"`
	CurrentReplicas int32  `json:"currentReplicas"`
	DesiredReplicas int32  `json:"desiredReplicas"`
}

type EventInfo struct {
	Namespace  string    `json:"namespace"`
	Type       string    `json:"type"`
	Reason     string    `json:"reason"`
	Message    string    `json:"message"`
	ObjectKind string    `json:"objectKind"`
	ObjectName string    `json:"objectName"`
	Count      int32     `json:"count"`
	LastSeen   time.Time `json:"lastSeen"`
}

type AppFootprint struct {
	Namespace     string           `json:"namespace"`
	Service       string           `json:"service"`
	ResolvedBy    string           `json:"resolvedBy"`
	DeployRunID   string           `json:"deployRunId"`
	CommitSHA     string           `json:"commitSha"`
	Workloads     []WorkloadInfo   `json:"workloads"`
	Pods          []PodInfo        `json:"pods"`
	Services      []ServiceInfo    `json:"services"`
	Ingresses     []IngressInfo    `json:"ingresses"`
	Claims        []ClaimInfo      `json:"claims"`
	Autoscalers   []AutoscalerInfo `json:"autoscalers"`
	WarningEvents []EventInfo      `json:"warningEvents"`
}

type FootprintQuery struct {
	RunID     string
	Service   string
	Namespace string
}

type ListQuery struct {
	Namespace string
	Kind      string
}

type CreateNamespaceRequest struct {
	Name        string            `json:"name"`
	QuotaPreset string            `json:"quotaPreset"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

type CreateClaimRequest struct {
	Namespace    string `json:"namespace"`
	Name         string `json:"name"`
	Size         string `json:"size"`
	StorageClass string `json:"storageClass"`
	AccessMode   string `json:"accessMode"`
}

type CreateResult struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	DryRun    bool   `json:"dryRun"`
	Created   bool   `json:"created"`
}

type ClusterAuditEntry struct {
	TenantID string
	ActorID  string
	Action   string
	Target   string
	DryRun   bool
	At       time.Time
}

type NamespaceCreateSpec struct {
	Name        string
	Labels      map[string]string
	Annotations map[string]string
	QuotaName   string
	Quota       *ClusterQuotaPreset
}

type ListPage[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}

func (p ListPage[T]) IsPartial() bool {
	return p.Partial
}

type NodeAggregate struct {
	NodesReady    int             `json:"nodesReady"`
	NodesNotReady int             `json:"nodesNotReady"`
	Allocatable   ResourceAmounts `json:"allocatable"`
	Truncated     bool            `json:"truncated"`
	Partial       bool            `json:"partial"`
}
