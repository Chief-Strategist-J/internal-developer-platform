/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOST API CONTRACTS (V.3 role 04)

 1. Role:
    - Typed request, response and event DTOs of the 34 /api/v1/docker/hosts operations plus the constants they share.
    - Field names and limits mirror src/api/contracts/openapi/kubernetes-workload-provisioning/v1/openapi.yaml and docker-runtime.schema.json.
 2. Invariants:
    - Secret values never appear in a response type; credentials travel only as SecretRef.
    - Zero inline comments below this header.
*/
package contracts

import (
	"errors"
	"time"
)

var ErrDockerImageMissing = errors.New("docker image is not present on the host")

const (
	DockerEndpointUnixSocket = "UNIX_SOCKET"
	DockerEndpointTCPTLS     = "TCP_TLS"
	DockerEndpointSSH        = "SSH"
	DockerEndpointAgent      = "AGENT"

	DockerHostRegistered  = "REGISTERED"
	DockerHostConnected   = "CONNECTED"
	DockerHostUnreachable = "UNREACHABLE"
	DockerHostDisabled    = "DISABLED"

	DBOpDelete = "DELETE"

	DockerSchemeUnix = "unix"
	DockerSchemeTCP  = "tcp"

	DockerIDPrefixHost      = "host_"
	DockerIDPrefixOperation = "op_"
	DockerIDRandomBytes     = 13

	DockerHostIDPattern      = `^host_[0-9a-f]{26}$`
	DockerHostNamePattern    = `^[a-z][a-z0-9-]{1,62}$`
	DockerObjectIDPattern    = `^[A-Za-z0-9][A-Za-z0-9_.:@-]{0,254}$`
	DockerResourceNameRegexp = `^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`
	DockerVolumeNameRegexp   = `^[A-Za-z0-9][A-Za-z0-9_.-]{0,254}$`
	DockerEnvKeyPattern      = `^[A-Za-z_][A-Za-z0-9_]{0,127}$`
	DockerImageTagPattern    = `^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`
	DockerDigestPattern      = `^sha256:[0-9a-f]{64}$`
	DockerCPUPattern         = `^([0-9]+(\.[0-9]+)?|[0-9]+m)$`
	DockerMemoryPattern      = `^([0-9]+)(Ki|Mi|Gi|Ti)$`
	DockerPlatformPattern    = `^[a-z0-9]+/[a-z0-9]+(/[a-z0-9]+)?$`
	DockerRegistryIDPattern  = `^reg_[0-9a-f]{26}$`

	DockerMaxHostLabels       = 64
	DockerMaxLabelValueLen    = 253
	DockerMaxEnv              = 500
	DockerMaxPorts            = 64
	DockerMaxNetworks         = 16
	DockerMaxMounts           = 64
	DockerMaxCommand          = 64
	DockerMaxAliases          = 16
	DockerMaxDriverOptions    = 16
	DockerMaxEnvValueLen      = 8192
	DockerMaxEventsPerPage    = 200
	DockerMaxImageRepoLen     = 255
	DockerMaxReasonLen        = 1000
	DockerMaxEventAttrs       = 32
	DockerMaxEventAttrLen     = 512
	DockerMaxEventIDLen       = 128
	DockerMaxStatusTextLen    = 255
	DockerUnixURLHost         = "docker"
	DockerDefaultVolumeDriver = "local"
	DockerDefaultSignal       = "SIGKILL"

	DockerNetworkDriverBridge  = "bridge"
	DockerNetworkDriverOverlay = "overlay"
	DockerNetworkDriverMacvlan = "macvlan"
	DockerNetworkDriverIPvlan  = "ipvlan"

	DockerRestartNo            = "NO"
	DockerRestartAlways        = "ALWAYS"
	DockerRestartOnFailure     = "ON_FAILURE"
	DockerRestartUnlessStopped = "UNLESS_STOPPED"

	DockerMountVolume = "VOLUME"
	DockerMountTmpfs  = "TMPFS"

	DockerLogStdout = "STDOUT"
	DockerLogStderr = "STDERR"

	DockerEventTypeContainer = "container"
	DockerEventTypeImage     = "image"
	DockerEventTypeNetwork   = "network"
	DockerEventTypeVolume    = "volume"
	DockerEventTypeDaemon    = "daemon"

	DockerOperationRunning   = "RUNNING"
	DockerOperationSucceeded = "SUCCEEDED"
	DockerOperationFailed    = "FAILED"
	DockerOperationKindPull  = "docker.image.pull"
	DockerResourceTypeImage  = "docker.image"

	QueryDockerStatus      = "status"
	QueryDockerLabel       = "label"
	QueryDockerSince       = "since"
	QueryDockerUntil       = "until"
	QueryDockerType        = "type"
	QueryDockerState       = "state"
	QueryDockerAppID       = "appId"
	QueryDockerForce       = "force"
	QueryDockerTail        = "tail"
	QueryDockerStream      = "stream"
	QueryDockerFollow      = "follow"
	QueryDockerConfirmName = "confirmName"
	QueryDockerApprovalID  = "volumeDeletionApprovalId"

	PathHostID      = "hostId"
	PathContainerID = "containerId"
	PathNetworkID   = "networkId"
	PathVolumeID    = "volumeId"
	PathImageID     = "imageId"

	AttrDockerHostID    = "app.docker.host.id"
	AttrDockerObjectID  = "app.docker.object.id"
	SpanDockerOpsPrefix = "docker_host.ops."
	SpanDockerEngine    = "docker_host.adapter.engine_call"
	SpanDockerStoreGet  = "docker_host.adapter.store.get"
	SpanDockerStoreList = "docker_host.adapter.store.list"
	SpanDockerStoreSave = "docker_host.adapter.store.save"

	AggDockerHost      = "docker_host"
	AggDockerContainer = "docker_container"

	EventTypeDockerHostRegistered  = "kubernetes-workload-provisioning.docker.host_registered.v1"
	EventTypeDockerHostConnected   = "kubernetes-workload-provisioning.docker.host_connected.v1"
	EventTypeDockerHostUnreachable = "kubernetes-workload-provisioning.docker.host_unreachable.v1"
	EventTypeDockerHostRemoved     = "kubernetes-workload-provisioning.docker.host_removed.v1"
	EventTypeDockerContainerState  = "kubernetes-workload-provisioning.docker.container_state_changed.v1"
	EventTypeDockerImagePulled     = "kubernetes-workload-provisioning.docker.image_pulled.v1"

	DockerEventKeyHost          = "host"
	DockerEventKeyHostID        = "hostId"
	DockerEventKeyReason        = "reason"
	DockerEventKeyContainerID   = "containerId"
	DockerEventKeyPrevState     = "previousState"
	DockerEventKeyState         = "state"
	DockerEventKeyExitCode      = "exitCode"
	DockerEventKeyAppID         = "appId"
	DockerEventKeyDeploymentID  = "deploymentId"
	DockerEventKeyImage         = "image"
	DockerEventKeyOperation     = "operation"
	DockerRuleVolumeNotApproved = "VOLUME_DELETION_NOT_APPROVED"
	DockerRuleContainerStart    = "CONTAINER_START_FAILED"
	DockerRulePullFailed        = "IMAGE_PULL_FAILED"
	DockerRuleHostNotConnected  = "DOCKER_HOST_NOT_CONNECTED"
	DockerRuleImageNotAdmitted  = "IMAGE_NOT_ADMITTED"
)

type SecretRef struct {
	Path     string `json:"path"`
	PublicID string `json:"publicId,omitempty"`
	Key      string `json:"key,omitempty"`
	Version  int    `json:"version,omitempty"`
}

type DockerHostEndpoint struct {
	Type    string `json:"type"`
	Address string `json:"address"`
}

type DockerEngineSummary struct {
	EngineVersion string `json:"engineVersion,omitempty"`
	APIVersion    string `json:"apiVersion,omitempty"`
	OS            string `json:"os,omitempty"`
	Architecture  string `json:"architecture,omitempty"`
}

type DockerHost struct {
	TenantID        string               `json:"tenantId"`
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	Endpoint        DockerHostEndpoint   `json:"endpoint"`
	CredentialRef   *SecretRef           `json:"credentialRef,omitempty"`
	Status          string               `json:"status"`
	Engine          *DockerEngineSummary `json:"engine,omitempty"`
	Labels          map[string]string    `json:"labels,omitempty"`
	LastConnectedAt *time.Time           `json:"lastConnectedAt,omitempty"`
	Version         int64                `json:"version"`
	CreatedAt       time.Time            `json:"createdAt"`
	UpdatedAt       time.Time            `json:"updatedAt"`
}

type DockerHostFilter struct {
	Status string
	Label  string
}

type RegisterDockerHostRequest struct {
	Name          string             `json:"name"`
	Endpoint      DockerHostEndpoint `json:"endpoint"`
	CredentialRef *SecretRef         `json:"credentialRef,omitempty"`
	Labels        map[string]string  `json:"labels,omitempty"`
}

type UpdateDockerHostRequest struct {
	Name          *string             `json:"name,omitempty"`
	Endpoint      *DockerHostEndpoint `json:"endpoint,omitempty"`
	CredentialRef *SecretRef          `json:"credentialRef,omitempty"`
	Labels        map[string]string   `json:"labels,omitempty"`
	Disabled      *bool               `json:"disabled,omitempty"`
}

type ConnectDockerHostRequest struct {
	TimeoutSeconds *int `json:"timeoutSeconds,omitempty"`
}

type DockerHostInfo struct {
	HostID            string    `json:"hostId"`
	ContainersRunning int       `json:"containersRunning"`
	ContainersPaused  int       `json:"containersPaused"`
	ContainersStopped int       `json:"containersStopped"`
	Images            int       `json:"images"`
	CPUCount          int       `json:"cpuCount,omitempty"`
	MemoryTotalBytes  int64     `json:"memoryTotalBytes,omitempty"`
	StorageDriver     string    `json:"storageDriver,omitempty"`
	KernelVersion     string    `json:"kernelVersion,omitempty"`
	OperatingSystem   string    `json:"operatingSystem,omitempty"`
	ObservedAt        time.Time `json:"observedAt"`
}

type DockerHostVersion struct {
	EngineVersion string     `json:"engineVersion"`
	APIVersion    string     `json:"apiVersion"`
	MinAPIVersion string     `json:"minApiVersion,omitempty"`
	GitCommit     string     `json:"gitCommit,omitempty"`
	GoVersion     string     `json:"goVersion,omitempty"`
	OS            string     `json:"os,omitempty"`
	Architecture  string     `json:"architecture,omitempty"`
	BuildTime     *time.Time `json:"buildTime,omitempty"`
}

type DockerHostStats struct {
	HostID           string    `json:"hostId"`
	MemoryTotalBytes int64     `json:"memoryTotalBytes,omitempty"`
	ContainerCount   int       `json:"containerCount"`
	CollectedAt      time.Time `json:"collectedAt"`
}

type DockerEvent struct {
	ID         string            `json:"id"`
	Time       time.Time         `json:"time"`
	Type       string            `json:"type"`
	Action     string            `json:"action"`
	ActorID    string            `json:"actorId,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type DockerEventQuery struct {
	Since time.Time
	Until time.Time
	Type  string
	Limit int
}

type ImageRef struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag,omitempty"`
	Digest     string `json:"digest,omitempty"`
}

type PortMapping struct {
	Name          string `json:"name,omitempty"`
	ContainerPort int    `json:"containerPort"`
	Protocol      string `json:"protocol"`
	HostPort      int    `json:"hostPort,omitempty"`
}

type ContainerMount struct {
	Type     string `json:"type"`
	Source   string `json:"source,omitempty"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

type ContainerNetworkAttachment struct {
	NetworkID string   `json:"networkId"`
	Name      string   `json:"name,omitempty"`
	IPAddress string   `json:"ipAddress,omitempty"`
	Aliases   []string `json:"aliases,omitempty"`
}

type DockerContainer struct {
	TenantID      string                       `json:"tenantId"`
	ID            string                       `json:"id"`
	HostID        string                       `json:"hostId"`
	Name          string                       `json:"name"`
	Image         ImageRef                     `json:"image"`
	State         string                       `json:"state"`
	StatusText    string                       `json:"statusText,omitempty"`
	ExitCode      *int                         `json:"exitCode,omitempty"`
	Health        string                       `json:"health,omitempty"`
	Ports         []PortMapping                `json:"ports,omitempty"`
	Networks      []ContainerNetworkAttachment `json:"networks,omitempty"`
	Mounts        []ContainerMount             `json:"mounts,omitempty"`
	RestartPolicy string                       `json:"restartPolicy,omitempty"`
	Labels        map[string]string            `json:"labels,omitempty"`
	AppID         string                       `json:"appId,omitempty"`
	DeploymentID  string                       `json:"deploymentId,omitempty"`
	CreatedAt     time.Time                    `json:"createdAt"`
	StartedAt     *time.Time                   `json:"startedAt,omitempty"`
	FinishedAt    *time.Time                   `json:"finishedAt,omitempty"`
}

type ContainerInspect struct {
	Container              DockerContainer `json:"container"`
	EnvironmentKeys        []string        `json:"environmentKeys,omitempty"`
	Command                []string        `json:"command,omitempty"`
	WorkingDir             string          `json:"workingDir,omitempty"`
	User                   string          `json:"user,omitempty"`
	RestartCount           int             `json:"restartCount"`
	OOMKilled              bool            `json:"oomKilled"`
	Privileged             bool            `json:"privileged"`
	ReadOnlyRootFilesystem bool            `json:"readOnlyRootFilesystem"`
	MemoryLimitBytes       int64           `json:"memoryLimitBytes"`
	CPULimitNanos          int64           `json:"cpuLimitNanos"`
}

type ContainerStats struct {
	ContainerID      string    `json:"containerId"`
	CPUPercent       float64   `json:"cpuPercent"`
	MemoryUsageBytes int64     `json:"memoryUsageBytes"`
	MemoryLimitBytes int64     `json:"memoryLimitBytes"`
	MemoryPercent    float64   `json:"memoryPercent"`
	NetworkRxBytes   int64     `json:"networkRxBytes"`
	NetworkTxBytes   int64     `json:"networkTxBytes"`
	BlockReadBytes   int64     `json:"blockReadBytes"`
	BlockWriteBytes  int64     `json:"blockWriteBytes"`
	Pids             int64     `json:"pids"`
	CollectedAt      time.Time `json:"collectedAt"`
}

type ContainerTop struct {
	Titles    []string   `json:"titles"`
	Processes [][]string `json:"processes"`
}

type LogLine struct {
	Sequence  int64     `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream,omitempty"`
	Source    string    `json:"source,omitempty"`
	Message   string    `json:"message"`
}

type DockerLogQuery struct {
	Since  *time.Time
	Tail   int
	Stream string
}

type ResourceSpec struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
}

type ContainerEnvInput struct {
	Key       string     `json:"key"`
	Value     *string    `json:"value,omitempty"`
	SecretRef *SecretRef `json:"secretRef,omitempty"`
}

type CreateContainerRequest struct {
	Name          string              `json:"name"`
	Image         ImageRef            `json:"image"`
	RegistryID    string              `json:"registryId,omitempty"`
	Env           []ContainerEnvInput `json:"env,omitempty"`
	Ports         []PortMapping       `json:"ports,omitempty"`
	Resources     *ResourceSpec       `json:"resources,omitempty"`
	NetworkIDs    []string            `json:"networkIds,omitempty"`
	Mounts        []ContainerMount    `json:"mounts,omitempty"`
	Command       []string            `json:"command,omitempty"`
	RestartPolicy string              `json:"restartPolicy,omitempty"`
	Labels        map[string]string   `json:"labels,omitempty"`
	Start         *bool               `json:"start,omitempty"`
}

type DockerContainerSpec struct {
	Name          string
	Image         string
	Env           []string
	Ports         []PortMapping
	MemoryBytes   int64
	NanoCPUs      int64
	NetworkIDs    []string
	Mounts        []ContainerMount
	Command       []string
	RestartPolicy string
	Labels        map[string]string
}

type StopContainerRequest struct {
	TimeoutSeconds *int `json:"timeoutSeconds,omitempty"`
}

type KillContainerRequest struct {
	Signal string `json:"signal,omitempty"`
}

type RenameContainerRequest struct {
	Name string `json:"name"`
}

type DockerNetworkContainer struct {
	ContainerID string `json:"containerId"`
	Name        string `json:"name,omitempty"`
	IPv4Address string `json:"ipv4Address,omitempty"`
}

type DockerNetwork struct {
	TenantID   string                   `json:"tenantId"`
	ID         string                   `json:"id"`
	HostID     string                   `json:"hostId"`
	Name       string                   `json:"name"`
	Driver     string                   `json:"driver"`
	Scope      string                   `json:"scope,omitempty"`
	Internal   bool                     `json:"internal"`
	Attachable bool                     `json:"attachable"`
	Subnet     string                   `json:"subnet,omitempty"`
	Gateway    string                   `json:"gateway,omitempty"`
	Containers []DockerNetworkContainer `json:"containers,omitempty"`
	Labels     map[string]string        `json:"labels,omitempty"`
	CreatedAt  time.Time                `json:"createdAt"`
}

type CreateNetworkRequest struct {
	Name       string            `json:"name"`
	Driver     string            `json:"driver,omitempty"`
	Internal   *bool             `json:"internal,omitempty"`
	Attachable *bool             `json:"attachable,omitempty"`
	Subnet     string            `json:"subnet,omitempty"`
	Gateway    string            `json:"gateway,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
}

type ConnectNetworkRequest struct {
	ContainerID string   `json:"containerId"`
	Aliases     []string `json:"aliases,omitempty"`
}

type DisconnectNetworkRequest struct {
	ContainerID string `json:"containerId"`
	Force       bool   `json:"force,omitempty"`
}

type DockerVolume struct {
	TenantID            string            `json:"tenantId"`
	ID                  string            `json:"id"`
	HostID              string            `json:"hostId"`
	Name                string            `json:"name"`
	Driver              string            `json:"driver"`
	SizeBytes           int64             `json:"sizeBytes,omitempty"`
	InUseByContainerIDs []string          `json:"inUseByContainerIds,omitempty"`
	AppID               string            `json:"appId,omitempty"`
	Retained            bool              `json:"retained"`
	Labels              map[string]string `json:"labels,omitempty"`
	CreatedAt           time.Time         `json:"createdAt"`
}

type CreateVolumeRequest struct {
	Name          string            `json:"name"`
	Driver        string            `json:"driver,omitempty"`
	DriverOptions map[string]string `json:"driverOptions,omitempty"`
	Labels        map[string]string `json:"labels,omitempty"`
}

type DockerVolumeSpec struct {
	Name          string
	Driver        string
	DriverOptions map[string]string
	Labels        map[string]string
}

type DockerNetworkSpec struct {
	Name       string
	Driver     string
	Internal   bool
	Attachable bool
	Subnet     string
	Gateway    string
	Labels     map[string]string
}

type HostImage struct {
	TenantID       string    `json:"tenantId"`
	ID             string    `json:"id"`
	HostID         string    `json:"hostId"`
	RepoTags       []string  `json:"repoTags"`
	RepoDigests    []string  `json:"repoDigests,omitempty"`
	SizeBytes      int64     `json:"sizeBytes"`
	ContainerCount int       `json:"containerCount,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

type PullImageRequest struct {
	Image      ImageRef `json:"image"`
	RegistryID string   `json:"registryId,omitempty"`
	Platform   string   `json:"platform,omitempty"`
}

type ResourceRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Href string `json:"href,omitempty"`
}

type AsyncOperationError struct {
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Retryable bool   `json:"retryable"`
}

type AsyncOperation struct {
	ID          string               `json:"id"`
	Kind        string               `json:"kind"`
	Status      string               `json:"status"`
	Resource    ResourceRef          `json:"resource"`
	StatusURL   string               `json:"statusUrl"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	CompletedAt *time.Time           `json:"completedAt,omitempty"`
	Error       *AsyncOperationError `json:"error,omitempty"`
	TraceID     string               `json:"traceId,omitempty"`
	RequestID   string               `json:"requestId,omitempty"`
}

type DockerTarget struct {
	HostID    string
	Type      string
	Address   string
	TLSBundle string
	Settings  DockerSettingsValues
}

type DockerParams struct {
	Enabled              bool
	EngineAPIVersion     string
	RequestTimeout       time.Duration
	PullTimeout          time.Duration
	DefaultConnectTime   time.Duration
	MaxConnectTime       time.Duration
	DefaultStopSeconds   int
	MaxStopSeconds       int
	MaxItems             int
	MaxResponseBytes     int64
	DefaultLogTail       int
	MaxLogTail           int
	AppIDLabelKey        string
	DeploymentIDLabelKey string
	RequestTimeoutMaxSec int
	PullTimeoutMaxSec    int
	MaxLogTailCeiling    int
	AllowedUnixSockets   []string
	AllowedTCPHosts      []string
}
