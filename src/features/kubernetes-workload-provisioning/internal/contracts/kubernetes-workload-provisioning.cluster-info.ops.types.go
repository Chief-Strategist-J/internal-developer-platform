/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER OPERATIONS CONTRACTS (V.3 role 04)

 1. Role:
    - Strictly typed request and response DTOs for Sections 3-10 (Cluster, Node, Namespace, Workload, Pod,
    Network, Storage, and ConfigMap/Secret-Metadata APIs).
 2. Invariants:
    - Zero untyped interface{}/any business containers; secrets expose metadata and key names only.
    - Zero inline comments below this header.
*/
package contracts

import "time"

const (
	ClusterIDDefault = "default"
	ClusterIDLocal   = "local"

	AuditActionUpdateClusterMeta = "cluster.metadata.update"
	AuditActionDeleteCluster     = "cluster.unregister"
	AuditActionRefreshCluster    = "cluster.refresh"
	AuditActionCordonNode        = "cluster.node.cordon"
	AuditActionUncordonNode      = "cluster.node.uncordon"
	AuditActionDrainNode         = "cluster.node.drain"
	AuditActionUpdateNS          = "cluster.namespace.update"
	AuditActionDeleteNS          = "cluster.namespace.delete"
	AuditActionCreateWorkload    = "cluster.workload.create"
	AuditActionUpdateWorkload    = "cluster.workload.update"
	AuditActionDeleteWorkload    = "cluster.workload.delete"
	AuditActionScaleWorkload     = "cluster.workload.scale"
	AuditActionRestartWorkload   = "cluster.workload.restart"
	AuditActionRollbackWorkload  = "cluster.workload.rollback"
	AuditActionDeletePod         = "cluster.pod.delete"
	AuditActionCreateService     = "cluster.service.create"
	AuditActionUpdateService     = "cluster.service.update"
	AuditActionDeleteService     = "cluster.service.delete"
	AuditActionDeletePVC         = "cluster.pvc.delete"
	AuditActionCreateConfigMap   = "cluster.configmap.create"
	AuditActionUpdateConfigMap   = "cluster.configmap.update"
	AuditActionDeleteConfigMap   = "cluster.configmap.delete"
	AuditActionUpsertSecret      = "cluster.secret.upsert"

	QueryType         = "type"
	QueryNode         = "node"
	QueryPhase        = "phase"
	QueryContainer    = "container"
	QueryTailLines    = "tailLines"
	QuerySinceSeconds = "sinceSeconds"
	QueryTimestamps   = "timestamps"
	QueryPrevious     = "previous"

	KindPod       = "Pod"
	KindCluster   = "Cluster"
	KindNamespace = "Namespace"
	KindService   = "Service"
	KindConfigMap = "ConfigMap"

	SpanClusterAPIPrefix          = "cluster_info.api."
	SpanClusterOpsPrefix          = "cluster_info.ops."
	SpanClusterMetaGet            = "cluster_info.adapter.metadata.get"
	SpanClusterMetaSave           = "cluster_info.adapter.metadata.save"
	AttrDBSystem                  = "db.system"
	AttrDBOperation               = "db.operation"
	DBSystemPostgres              = "postgresql"
	DBOpSelect                    = "SELECT"
	DBOpUpsert                    = "UPSERT"
	SpanClusterEventEmit          = "cluster_info.adapter.outbox.emit"
	DBOpInsert                    = "INSERT"
	DBOpUpdate                    = "UPDATE"
	AttrDBTenantID                = "tenant.id"
	AttrDBWorkloadID              = "workload.id"
	SpanDBWorkloadInsert          = "db.insert workload_provisions"
	SpanDBWorkloadSelect          = "db.select workload_provisions"
	SpanDBWorkloadUpdate          = "db.update workload_provisions"
	SpanDBTimelineInsert          = "db.insert incident_timeline_events"
	SpanDBTimelineSelect          = "db.select incident_timeline_events"
	SpanWorkloadValidateInputs    = "kubernetes.workload.rules.validate_inputs"
	SpanWorkloadEvaluateMutations = "kubernetes.workload.rules.evaluate_mutations"
	SpanWorkloadValidateDecommit  = "kubernetes.workload.rules.validate_decommission"
	SpanWorkloadMachineTransition = "kubernetes.workload.machine.transition"
	SpanWorkloadPortImageSecurity = "kubernetes.workload.port.image_security"
	SpanWorkloadPortIdentity      = "kubernetes.workload.port.identity"
	SpanWorkloadPortRegime        = "kubernetes.workload.port.platform_regime"
	SpanWorkloadPortPolicyGuard   = "kubernetes.workload.port.policy_exception"
	SpanWorkloadPortKMS           = "kubernetes.workload.port.kms"
	SpanWorkloadPortAsyncDrift    = "kubernetes.workload.port.async_drift"
	EventStateTransition          = "state.transition"
	AttrStateFrom                 = "state.from"
	AttrStateTo                   = "state.to"
	AttrStateEvent                = "state.event"
	EventErrorRecovered           = "error.recovered"
	AttrRecoveryKind              = "recovery.kind"
	AttrOriginSpanID              = "origin.span_id"
	RecoveryRejectPersist         = "reject_persist"
	RecoveryDegradePersist        = "degrade_persist"
	RecoveryObserveReadiness      = "observe_readiness"
	RecoveryReplayManifests       = "replay_manifests"
	RecoveryPolicyException       = "policy_exception_lookup"
	RecoveryTransition            = "state_transition"
	RecoveryPartialOverview       = "partial_overview"
	RecoveryNamespaceLimits       = "namespace_limits"
	RecoveryOptionalPDB           = "optional_pdb"
	RecoveryHostContainers        = "host_containers"
	OutboxTraceKey                = "trace_carrier"
	ClusterOwnerGlobal            = "~"
	ClusterEventSource            = "kubernetes-workload-provisioning"
	EventSourcePrefix             = "kubernetes-workload-provisioning."
	EventVersionSuffix            = ".v1"
	EventAggCluster               = "cluster"
	EventAggNode                  = "node"
	EventAggWorkload              = "workload"
	EventAggPod                   = "pod"
	EventAggNamespace             = "namespace"
	EventAggSecret                = "secret"
	EventKeyEventID               = "eventId"
	EventKeyOccurredAt            = "occurredAt"
	EventKeyTenantID              = "tenantId"
	EventKeyActorID               = "actorId"
	EventKeyClusterID             = "clusterId"
	EventKeyTraceID               = "traceId"
	EventKeyRequestID             = "requestId"
	EventKeyCorrelationID         = "correlationId"
	EventKeyCausationID           = "causationId"
	EventKeyAction                = "action"
	EventEmitMaxAttempts          = 3
	EventEmitBackoff              = 100 * time.Millisecond
	LogEventEmitDropped           = "cluster.event.emit_dropped"
	SpanClusterK8sCall            = "cluster_info.adapter.k8s_call"
	AttrClusterID                 = "app.cluster.id"
	AttrNamespace                 = "k8s.namespace.name"
	AttrResourceKind              = "k8s.resource.kind"
	AttrResourceName              = "k8s.resource.name"
	AttrOperation                 = "app.operation"
	AttrResult                    = "app.result"
	AttrIdempotent                = "app.k8s.idempotent"
	PathClusterID                 = "clusterId"
	PathNamespace                 = "namespace"
	PathName                      = "name"
	PathKind                      = "kind"
	PathPodName                   = "podName"
	PathNodeName                  = "nodeName"
	ResultOK                      = "ok"
	ResultError                   = "error"

	MinLogTailLines     = int64(1)
	DefaultLogTailLines = int64(200)
	MaxLogTailLines     = int64(5000)
	MaxLogBytes         = 1 << 20
	MaxScaleReplicas    = int32(1000)
)

type ClusterDetail struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	DisplayName   string            `json:"displayName"`
	Description   string            `json:"description"`
	Environment   string            `json:"environment"`
	Location      string            `json:"location"`
	Provider      string            `json:"provider"`
	ServerVersion string            `json:"serverVersion"`
	Platform      string            `json:"platform"`
	Reachable     bool              `json:"reachable"`
	Status        string            `json:"status"`
	Labels        map[string]string `json:"labels"`
	Annotations   map[string]string `json:"annotations"`
	Version       int64             `json:"version"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
	OwnerID       string            `json:"-"`
}

type UpdateClusterMetadataRequest struct {
	DisplayName *string           `json:"displayName"`
	Description *string           `json:"description"`
	Environment *string           `json:"environment"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
}

type ClusterConnectResult struct {
	ClusterID     string    `json:"clusterId"`
	Connected     bool      `json:"connected"`
	Reachable     bool      `json:"reachable"`
	ServerVersion string    `json:"serverVersion"`
	Platform      string    `json:"platform"`
	Provider      string    `json:"provider"`
	LatencyMs     int64     `json:"latencyMs"`
	Reason        string    `json:"reason,omitempty"`
	CheckedAt     time.Time `json:"checkedAt"`
}

type ComponentHealth struct {
	Name    string `json:"name"`
	Healthy bool   `json:"healthy"`
	Message string `json:"message,omitempty"`
}

type ClusterHealthReport struct {
	ClusterID     string            `json:"clusterId"`
	Status        string            `json:"status"`
	Reachable     bool              `json:"reachable"`
	NodesReady    int               `json:"nodesReady"`
	NodesNotReady int               `json:"nodesNotReady"`
	PodsByPhase   map[string]int    `json:"podsByPhase"`
	WarningEvents int               `json:"warningEvents"`
	Components    []ComponentHealth `json:"components"`
	Partial       bool              `json:"partial"`
	CheckedAt     time.Time         `json:"checkedAt"`
}

type ClusterVersionInfo struct {
	ClusterID  string `json:"clusterId"`
	GitVersion string `json:"gitVersion"`
	Major      string `json:"major"`
	Minor      string `json:"minor"`
	Platform   string `json:"platform"`
	Provider   string `json:"provider"`
	GoVersion  string `json:"goVersion"`
	Compiler   string `json:"compiler"`
	BuildDate  string `json:"buildDate"`
}

type APIResourceCapability struct {
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Namespaced bool     `json:"namespaced"`
	Verbs      []string `json:"verbs"`
}

type APIGroupCapability struct {
	GroupVersion string                  `json:"groupVersion"`
	Resources    []APIResourceCapability `json:"resources"`
}

type ClusterCapabilities struct {
	ClusterID string               `json:"clusterId"`
	Groups    []APIGroupCapability `json:"groups"`
	Truncated bool                 `json:"truncated"`
	Partial   bool                 `json:"partial"`
}

type ClusterRefreshResult struct {
	ClusterID      string    `json:"clusterId"`
	Reachable      bool      `json:"reachable"`
	ServerVersion  string    `json:"serverVersion"`
	NodeCount      int       `json:"nodeCount"`
	NamespaceCount int       `json:"namespaceCount"`
	RefreshedAt    time.Time `json:"refreshedAt"`
}

type NodeAddress struct {
	Type    string `json:"type"`
	Address string `json:"address"`
}

type NodeDetailInfo struct {
	NodeInfo
	Labels           map[string]string `json:"labels"`
	Annotations      map[string]string `json:"annotations"`
	Addresses        []NodeAddress     `json:"addresses"`
	PodCIDR          string            `json:"podCidr"`
	ContainerRuntime string            `json:"containerRuntime"`
	KernelVersion    string            `json:"kernelVersion"`
	CreatedAt        time.Time         `json:"createdAt"`
}

type NodeMetricsInfo struct {
	NodeName             string          `json:"nodeName"`
	Capacity             ResourceAmounts `json:"capacity"`
	Allocatable          ResourceAmounts `json:"allocatable"`
	Requested            ResourceAmounts `json:"requested"`
	Limits               ResourceAmounts `json:"limits"`
	Usage                ResourceAmounts `json:"usage"`
	CPUUtilizationPct    float64         `json:"cpuUtilizationPct"`
	MemoryUtilizationPct float64         `json:"memoryUtilizationPct"`
	PodCount             int             `json:"podCount"`
}

type DrainNodeRequest struct {
	GracePeriodSeconds *int64 `json:"gracePeriodSeconds"`
	IgnoreDaemonSets   *bool  `json:"ignoreDaemonSets"`
	DeleteEmptyDirData bool   `json:"deleteEmptyDirData"`
	Force              bool   `json:"force"`
	DryRun             bool   `json:"dryRun"`
}

type DrainNodeResult struct {
	NodeName    string   `json:"nodeName"`
	Cordoned    bool     `json:"cordoned"`
	DryRun      bool     `json:"dryRun"`
	EvictedPods []string `json:"evictedPods"`
	SkippedPods []string `json:"skippedPods"`
}

type UpdateNamespaceRequest struct {
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
}

type DeleteResult struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Deleted   bool   `json:"deleted"`
}

type EnvVarRef struct {
	Name         string `json:"name"`
	Value        string `json:"value,omitempty"`
	ConfigMapRef string `json:"configMapRef,omitempty"`
	SecretRef    string `json:"secretRef,omitempty"`
	Key          string `json:"key,omitempty"`
}

type CreateClusterWorkloadRequest struct {
	Kind          string            `json:"kind"`
	Namespace     string            `json:"namespace"`
	Name          string            `json:"name"`
	Image         string            `json:"image"`
	Replicas      int32             `json:"replicas"`
	Port          int32             `json:"port"`
	ContainerName string            `json:"containerName"`
	Command       []string          `json:"command"`
	Args          []string          `json:"args"`
	Env           []EnvVarRef       `json:"env"`
	CPURequest    string            `json:"cpuRequest"`
	CPULimit      string            `json:"cpuLimit"`
	MemoryRequest string            `json:"memoryRequest"`
	MemoryLimit   string            `json:"memoryLimit"`
	Schedule      string            `json:"schedule"`
	Labels        map[string]string `json:"labels"`
	Annotations   map[string]string `json:"annotations"`
}

type UpdateClusterWorkloadRequest struct {
	Image         *string           `json:"image"`
	Replicas      *int32            `json:"replicas"`
	CPURequest    *string           `json:"cpuRequest"`
	CPULimit      *string           `json:"cpuLimit"`
	MemoryRequest *string           `json:"memoryRequest"`
	MemoryLimit   *string           `json:"memoryLimit"`
	Paused        *bool             `json:"paused"`
	Suspend       *bool             `json:"suspend"`
	Labels        map[string]string `json:"labels"`
	Annotations   map[string]string `json:"annotations"`
	NodeName      *string           `json:"nodeName"`
}

type ScaleWorkloadRequest struct {
	Replicas *int32 `json:"replicas"`
}

type RollbackWorkloadRequest struct {
	Revision *int64 `json:"revision"`
}

type WorkloadConditionInfo struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type WorkloadDetail struct {
	WorkloadInfo
	Available       int32                   `json:"available"`
	Updated         int32                   `json:"updated"`
	Strategy        string                  `json:"strategy"`
	Selector        map[string]string       `json:"selector"`
	Annotations     map[string]string       `json:"annotations"`
	Conditions      []WorkloadConditionInfo `json:"conditions"`
	Revision        int64                   `json:"revision"`
	ResourceVersion string                  `json:"resourceVersion"`
	Paused          bool                    `json:"paused"`
}

type WorkloadRevision struct {
	Revision  int64     `json:"revision"`
	Name      string    `json:"name"`
	Images    []string  `json:"images"`
	Replicas  int32     `json:"replicas"`
	Current   bool      `json:"current"`
	CreatedAt time.Time `json:"createdAt"`
}

type WorkloadStatusInfo struct {
	Kind               string                  `json:"kind"`
	Namespace          string                  `json:"namespace"`
	Name               string                  `json:"name"`
	Desired            int32                   `json:"desired"`
	Ready              int32                   `json:"ready"`
	Updated            int32                   `json:"updated"`
	Available          int32                   `json:"available"`
	ObservedGeneration int64                   `json:"observedGeneration"`
	Healthy            bool                    `json:"healthy"`
	Conditions         []WorkloadConditionInfo `json:"conditions"`
}

type ContainerPortInfo struct {
	Name          string `json:"name"`
	ContainerPort int32  `json:"containerPort"`
	Protocol      string `json:"protocol"`
}

type ContainerInfo struct {
	Name                  string              `json:"name"`
	Image                 string              `json:"image"`
	Init                  bool                `json:"init"`
	Ready                 bool                `json:"ready"`
	RestartCount          int32               `json:"restartCount"`
	State                 string              `json:"state"`
	StateReason           string              `json:"stateReason"`
	LastTerminationReason string              `json:"lastTerminationReason"`
	Ports                 []ContainerPortInfo `json:"ports"`
	Requests              map[string]string   `json:"requests"`
	Limits                map[string]string   `json:"limits"`
	VolumeMounts          []string            `json:"volumeMounts"`
}

type PodConditionInfo struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

type PodDetailInfo struct {
	PodInfo
	PodIP           string             `json:"podIp"`
	HostIP          string             `json:"hostIp"`
	QoSClass        string             `json:"qosClass"`
	ServiceAccount  string             `json:"serviceAccount"`
	Labels          map[string]string  `json:"labels"`
	Annotations     map[string]string  `json:"annotations"`
	Conditions      []PodConditionInfo `json:"conditions"`
	Containers      []ContainerInfo    `json:"containers"`
	Volumes         []MountedVolume    `json:"volumes"`
	ResourceVersion string             `json:"resourceVersion"`
	CreatedAt       time.Time          `json:"createdAt"`
}

type PodLogsQuery struct {
	Container    string
	TailLines    int64
	SinceSeconds int64
	Timestamps   bool
	Previous     bool
}

type PodLogsResponse struct {
	Namespace string   `json:"namespace"`
	PodName   string   `json:"podName"`
	Container string   `json:"container"`
	Lines     []string `json:"lines"`
	Truncated bool     `json:"truncated"`
}

type PodMetricsInfo struct {
	Namespace  string            `json:"namespace"`
	PodName    string            `json:"podName"`
	Phase      string            `json:"phase"`
	Usage      map[string]string `json:"usage"`
	Requests   map[string]string `json:"requests"`
	Limits     map[string]string `json:"limits"`
	Containers []ContainerInfo   `json:"containers"`
}

type PodExecRequest struct {
	Container string   `json:"container"`
	Command   []string `json:"command"`
	TTY       bool     `json:"tty"`
}

type ServicePortSpec struct {
	Name       string `json:"name"`
	Port       int32  `json:"port"`
	TargetPort int32  `json:"targetPort"`
	Protocol   string `json:"protocol"`
	NodePort   int32  `json:"nodePort"`
}

type CreateServiceRequest struct {
	Namespace string            `json:"namespace"`
	Name      string            `json:"name"`
	Type      string            `json:"type"`
	Selector  map[string]string `json:"selector"`
	Ports     []ServicePortSpec `json:"ports"`
	Labels    map[string]string `json:"labels"`
}

type UpdateServiceRequest struct {
	Type     *string           `json:"type"`
	Selector map[string]string `json:"selector"`
	Ports    []ServicePortSpec `json:"ports"`
	Labels   map[string]string `json:"labels"`
}

type EndpointPortInfo struct {
	Name     string `json:"name"`
	Port     int32  `json:"port"`
	Protocol string `json:"protocol"`
}

type EndpointInfo struct {
	Namespace         string             `json:"namespace"`
	Name              string             `json:"name"`
	ServiceName       string             `json:"serviceName"`
	AddressType       string             `json:"addressType"`
	ReadyAddresses    []string           `json:"readyAddresses"`
	NotReadyAddresses []string           `json:"notReadyAddresses"`
	Ports             []EndpointPortInfo `json:"ports"`
}

type ConfigMapInfo struct {
	Namespace       string            `json:"namespace"`
	Name            string            `json:"name"`
	Keys            []string          `json:"keys"`
	BinaryKeys      []string          `json:"binaryKeys"`
	Labels          map[string]string `json:"labels"`
	ResourceVersion string            `json:"resourceVersion"`
	CreatedAt       time.Time         `json:"createdAt"`
}

type ConfigMapDetail struct {
	ConfigMapInfo
	Data map[string]string `json:"data"`
}

type CreateConfigMapRequest struct {
	Namespace string            `json:"namespace"`
	Name      string            `json:"name"`
	Data      map[string]string `json:"data"`
	Labels    map[string]string `json:"labels"`
}

type UpdateConfigMapRequest struct {
	Data   map[string]string `json:"data"`
	Labels map[string]string `json:"labels"`
}

type SecretMetadataInfo struct {
	Namespace       string            `json:"namespace"`
	Name            string            `json:"name"`
	Type            string            `json:"type"`
	Keys            []string          `json:"keys"`
	Labels          map[string]string `json:"labels"`
	ResourceVersion string            `json:"resourceVersion"`
	CreatedAt       time.Time         `json:"createdAt"`
}

type CreateSecretRequest struct {
	Namespace  string            `json:"namespace"`
	Name       string            `json:"name"`
	Type       string            `json:"type"`
	Data       map[string]string `json:"data"`
	StringData map[string]string `json:"stringData"`
	Labels     map[string]string `json:"labels"`
	Upsert     bool              `json:"upsert"`
}

type ClusterMetadataRecord struct {
	OwnerID     string
	ClusterID   string
	DisplayName string
	Description string
	Environment string
	Labels      map[string]string
	Annotations map[string]string
	Version     int64
	Deleted     bool
	UpdatedAt   time.Time
}

type ClusterEvent struct {
	ID            string
	Type          string
	AggregateType string
	AggregateID   string
	TenantID      string
	OccurredAt    time.Time
	Payload       map[string]any
}

const (
	EventTypeClusterRegistered   = "kubernetes-workload-provisioning.cluster.registered.v1"
	EventTypeClusterUpdated      = "kubernetes-workload-provisioning.cluster.updated.v1"
	EventTypeClusterUnregistered = "kubernetes-workload-provisioning.cluster.unregistered.v1"
	EventTypeNodeCordoned        = "kubernetes-workload-provisioning.node.cordoned.v1"
	EventTypeNodeUncordoned      = "kubernetes-workload-provisioning.node.uncordoned.v1"
	EventTypeNodeDrained         = "kubernetes-workload-provisioning.node.drained.v1"
	EventTypeWorkloadScaled      = "kubernetes-workload-provisioning.workload.scaled.v1"
	EventTypeWorkloadRestarted   = "kubernetes-workload-provisioning.workload.restarted.v1"
	EventTypeWorkloadRolledBack  = "kubernetes-workload-provisioning.workload.rolled-back.v1"
	EventTypeWorkloadDeleted     = "kubernetes-workload-provisioning.workload.deleted.v1"
	EventTypePodDeleted          = "kubernetes-workload-provisioning.pod.deleted.v1"
	EventTypeNamespaceCreated    = "kubernetes-workload-provisioning.namespace.created.v1"
	EventTypeNamespaceDeleted    = "kubernetes-workload-provisioning.namespace.deleted.v1"
	EventTypeSecretUpserted      = "kubernetes-workload-provisioning.secret.upserted.v1"
)

const (
	SpanK8sGetManifests     = "k8s.adapter.get_applied_manifests"
	SpanK8sGetQuota         = "k8s.adapter.get_namespace_quota"
	SpanK8sObserveReadiness = "k8s.adapter.observe_readiness"
	SpanGitOpsCommit        = "gitops.adapter.commit_manifests"
	SpanGitOpsRevert        = "gitops.adapter.revert_manifests"
)
