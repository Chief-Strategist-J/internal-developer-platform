/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS, BUILDS & COMPOSE CONTRACTS (V.3 role 06, AP-72)

 1. Role:
    - Defines closed JSON request DTOs and OpenAPI response entities for Applications, Builds,
    Application Deployments (Kubernetes + Docker targets), Compose Projects, and AsyncOperations.
 2. Invariants:
    - Every function <= 30 non-blank lines; zero inline comments below this header.
*/
package contracts

import "time"

type ActorRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type ResourceRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Href string `json:"href,omitempty"`
}

type AsyncOperation struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Status      string      `json:"status"`
	Resource    ResourceRef `json:"resource"`
	StatusURL   string      `json:"statusUrl"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   *time.Time  `json:"updatedAt,omitempty"`
	CompletedAt *time.Time  `json:"completedAt,omitempty"`
	Error       any         `json:"error,omitempty"`
	TraceID     string      `json:"traceId,omitempty"`
	RequestID   string      `json:"requestId,omitempty"`
}

type AppSource struct {
	RepositoryID    string `json:"repositoryId,omitempty"`
	Branch          string `json:"branch,omitempty"`
	DockerfilePath  string `json:"dockerfilePath,omitempty"`
	ContextDir      string `json:"contextDir,omitempty"`
	ImageRepository string `json:"imageRepository,omitempty"`
	RegistryID      string `json:"registryId,omitempty"`
}

type Application struct {
	TenantID    string            `json:"tenantId"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	DisplayName string            `json:"displayName,omitempty"`
	Description string            `json:"description,omitempty"`
	Status      string            `json:"status"`
	Source      *AppSource        `json:"source,omitempty"`
	OwnerTeam   string            `json:"ownerTeam,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Version     int64             `json:"version"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

type RegisterApplicationRequest struct {
	Name        string            `json:"name"`
	DisplayName string            `json:"displayName,omitempty"`
	Description string            `json:"description,omitempty"`
	Source      *AppSource        `json:"source,omitempty"`
	OwnerTeam   string            `json:"ownerTeam,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
}

type UpdateApplicationRequest struct {
	DisplayName *string           `json:"displayName,omitempty"`
	Description *string           `json:"description,omitempty"`
	Source      *AppSource        `json:"source,omitempty"`
	OwnerTeam   *string           `json:"ownerTeam,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Archived    *bool             `json:"archived,omitempty"`
}

type ImageRef struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag,omitempty"`
	Digest     string `json:"digest,omitempty"`
}

type DeploymentTarget struct {
	Type       string   `json:"type"`
	HostID     string   `json:"hostId,omitempty"`
	NetworkIDs []string `json:"networkIds,omitempty"`
	ClusterID  string   `json:"clusterId,omitempty"`
	Namespace  string   `json:"namespace,omitempty"`
}

type CanaryStepSpec struct {
	Weight       int `json:"weight,omitempty"`
	PauseSeconds int `json:"pauseSeconds,omitempty"`
}

type DeploymentStrategy struct {
	Type                  string           `json:"type"`
	MaxSurge              *int             `json:"maxSurge,omitempty"`
	MaxUnavailable        *int             `json:"maxUnavailable,omitempty"`
	AutoPromote           *bool            `json:"autoPromote,omitempty"`
	PromoteAfterSeconds   *int             `json:"promoteAfterSeconds,omitempty"`
	Steps                 []CanaryStepSpec `json:"steps,omitempty"`
	AutoRollbackOnFailure *bool            `json:"autoRollbackOnFailure,omitempty"`
}

type PortMapping struct {
	Name          string `json:"name,omitempty"`
	ContainerPort int    `json:"containerPort"`
	Protocol      string `json:"protocol"`
	HostPort      *int   `json:"hostPort,omitempty"`
}

type ResourceSpec struct {
	CPU    string `json:"cpu,omitempty"`
	Memory string `json:"memory,omitempty"`
}

type HealthCheckSpec struct {
	Type               string   `json:"type"`
	Path               string   `json:"path,omitempty"`
	Port               *int     `json:"port,omitempty"`
	Command            []string `json:"command,omitempty"`
	IntervalSeconds    *int     `json:"intervalSeconds,omitempty"`
	TimeoutSeconds     *int     `json:"timeoutSeconds,omitempty"`
	Retries            *int     `json:"retries,omitempty"`
	StartPeriodSeconds *int     `json:"startPeriodSeconds,omitempty"`
}

type RuntimeSpec struct {
	Replicas      int              `json:"replicas"`
	Ports         []PortMapping    `json:"ports,omitempty"`
	Resources     *ResourceSpec    `json:"resources,omitempty"`
	HealthCheck   *HealthCheckSpec `json:"healthCheck,omitempty"`
	RestartPolicy string           `json:"restartPolicy,omitempty"`
	Command       []string         `json:"command,omitempty"`
	Args          []string         `json:"args,omitempty"`
}

type AppEnvironment struct {
	TenantID            string           `json:"tenantId"`
	Name                string           `json:"name"`
	AppID               string           `json:"appId"`
	Target              DeploymentTarget `json:"target"`
	Status              string           `json:"status"`
	CurrentDeploymentID string           `json:"currentDeploymentId,omitempty"`
	RequiresApproval    bool             `json:"requiresApproval,omitempty"`
	Version             int64            `json:"version"`
	CreatedAt           time.Time        `json:"createdAt"`
}

type CreateAppEnvironmentRequest struct {
	Name             string           `json:"name"`
	Target           DeploymentTarget `json:"target"`
	RequiresApproval bool             `json:"requiresApproval,omitempty"`
}

type AppEnvironmentSummary struct {
	Name                string     `json:"name"`
	TargetType          string     `json:"targetType"`
	Status              string     `json:"status"`
	CurrentDeploymentID string     `json:"currentDeploymentId,omitempty"`
	Image               *ImageRef  `json:"image,omitempty"`
	DeployedAt          *time.Time `json:"deployedAt,omitempty"`
	Health              string     `json:"health,omitempty"`
}

type ApplicationOverview struct {
	Application       Application             `json:"application"`
	Environments      []AppEnvironmentSummary `json:"environments"`
	LastBuildID       string                  `json:"lastBuildId,omitempty"`
	LastBuildStatus   string                  `json:"lastBuildStatus,omitempty"`
	OpenIncidentCount int                     `json:"openIncidentCount"`
	FiringAlertCount  int                     `json:"firingAlertCount"`
}

type ApplicationActivityEntry struct {
	ID         string       `json:"id"`
	Type       string       `json:"type"`
	OccurredAt time.Time    `json:"occurredAt"`
	Actor      *ActorRef    `json:"actor,omitempty"`
	Summary    string       `json:"summary"`
	Resource   *ResourceRef `json:"resource,omitempty"`
	TraceID    string       `json:"traceId,omitempty"`
}

type ApplicationConfigurationSummary struct {
	AppID        string           `json:"appId"`
	Source       *AppSource       `json:"source,omitempty"`
	Environments []AppEnvironment `json:"environments"`
}

type AppStorageVolume struct {
	ID          string    `json:"id"`
	Environment string    `json:"environment"`
	Name        string    `json:"name"`
	VolumeType  string    `json:"volumeType"`
	MountPath   string    `json:"mountPath"`
	SizeBytes   *int64    `json:"sizeBytes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ApplicationStorage struct {
	AppID   string             `json:"appId"`
	Volumes []AppStorageVolume `json:"volumes"`
}

type BuildSource struct {
	RepositoryID string `json:"repositoryId"`
	Ref          string `json:"ref"`
	CommitSHA    string `json:"commitSha"`
}

type BuildStage struct {
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Message    string     `json:"message,omitempty"`
}

type BuildScanSummary struct {
	Verdict   string     `json:"verdict"`
	Critical  int        `json:"critical"`
	High      int        `json:"high"`
	Medium    int        `json:"medium"`
	Low       int        `json:"low"`
	ScannedAt *time.Time `json:"scannedAt,omitempty"`
}

type Build struct {
	TenantID       string            `json:"tenantId"`
	ID             string            `json:"id"`
	AppID          string            `json:"appId"`
	Status         string            `json:"status"`
	Trigger        map[string]any    `json:"trigger,omitempty"`
	Source         BuildSource       `json:"source"`
	DockerfilePath string            `json:"dockerfilePath,omitempty"`
	ContextDir     string            `json:"contextDir,omitempty"`
	Stages         []BuildStage      `json:"stages"`
	ImageRef       *ImageRef         `json:"imageRef,omitempty"`
	RegistryID     string            `json:"registryId,omitempty"`
	Scan           *BuildScanSummary `json:"scan,omitempty"`
	RetryOfBuildID string            `json:"retryOfBuildId,omitempty"`
	FailureStage   string            `json:"failureStage,omitempty"`
	FailureMessage string            `json:"failureMessage,omitempty"`
	Version        int64             `json:"version"`
	CreatedAt      time.Time         `json:"createdAt"`
	StartedAt      *time.Time        `json:"startedAt,omitempty"`
	CompletedAt    *time.Time        `json:"completedAt,omitempty"`
}

type TriggerBuildRequest struct {
	RepositoryID   string            `json:"repositoryId"`
	Ref            string            `json:"ref"`
	CommitSHA      string            `json:"commitSha,omitempty"`
	DockerfilePath string            `json:"dockerfilePath,omitempty"`
	ContextDir     string            `json:"contextDir,omitempty"`
	BuildArgs      map[string]string `json:"buildArgs,omitempty"`
	RegistryID     string            `json:"registryId,omitempty"`
	Tags           []string          `json:"tags,omitempty"`
	RunTests       *bool             `json:"runTests,omitempty"`
}

type BuildArtifact struct {
	TenantID  string    `json:"tenantId"`
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Digest    string    `json:"digest,omitempty"`
	SizeBytes *int64    `json:"sizeBytes,omitempty"`
	Location  string    `json:"location,omitempty"`
	Immutable bool      `json:"immutable"`
	CreatedAt time.Time `json:"createdAt"`
}

type LogLine struct {
	Sequence  int64     `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream,omitempty"`
	Source    string    `json:"source,omitempty"`
	Message   string    `json:"message"`
}

type DeploymentPhase struct {
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	Message    string     `json:"message,omitempty"`
}

type DeploymentFailure struct {
	Category          string `json:"category"`
	Phase             string `json:"phase"`
	Message           string `json:"message"`
	ImagePulled       bool   `json:"imagePulled"`
	ContainerStarted  bool   `json:"containerStarted"`
	HealthCheckPassed bool   `json:"healthCheckPassed"`
	Retryable         bool   `json:"retryable"`
	AutoRollback      any    `json:"autoRollback,omitempty"`
}

type RollbackInfo struct {
	RolledBackFromID         string `json:"rolledBackFromId"`
	Reason                   string `json:"reason,omitempty"`
	Scope                    string `json:"scope"`
	DatabaseMigrationsStored bool   `json:"databaseMigrationsRestored"`
}

type DeploymentLinks struct {
	Self   string `json:"self,omitempty"`
	Status string `json:"status,omitempty"`
	Logs   string `json:"logs,omitempty"`
	Events string `json:"events,omitempty"`
	Diff   string `json:"diff,omitempty"`
	Build  string `json:"build,omitempty"`
	App    string `json:"app,omitempty"`
}

type ApplicationDeployment struct {
	TenantID             string             `json:"tenantId"`
	ID                   string             `json:"id"`
	AppID                string             `json:"appId"`
	Environment          string             `json:"environment"`
	Target               DeploymentTarget   `json:"target"`
	Image                ImageRef           `json:"image"`
	Runtime              RuntimeSpec        `json:"runtime"`
	Strategy             DeploymentStrategy `json:"strategy"`
	Status               string             `json:"status"`
	Phases               []DeploymentPhase  `json:"phases,omitempty"`
	Failure              *DeploymentFailure `json:"failure,omitempty"`
	Rollback             *RollbackInfo      `json:"rollback,omitempty"`
	BuildID              string             `json:"buildId,omitempty"`
	PreviousDeploymentID string             `json:"previousDeploymentId,omitempty"`
	Reason               string             `json:"reason,omitempty"`
	RequestedBy          *ActorRef          `json:"requestedBy,omitempty"`
	Version              int64              `json:"version"`
	CreatedAt            time.Time          `json:"createdAt"`
	UpdatedAt            time.Time          `json:"updatedAt"`
	CompletedAt          *time.Time         `json:"completedAt,omitempty"`
	Links                *DeploymentLinks   `json:"links,omitempty"`
	Network              *DeploymentNetwork `json:"-"`
}

type CreateDeploymentRequest struct {
	Environment string             `json:"environment"`
	Image       ImageRef           `json:"image"`
	Runtime     RuntimeSpec        `json:"runtime"`
	Strategy    DeploymentStrategy `json:"strategy"`
	BuildID     string             `json:"buildId,omitempty"`
	Reason      string             `json:"reason,omitempty"`
	ApprovalID  string             `json:"approvalId,omitempty"`
	Network     *DeploymentNetwork `json:"network,omitempty"`
}

type DeploymentNetwork struct {
	MeshEnabled bool   `json:"meshEnabled"`
	DomainID    string `json:"domainId,omitempty"`
	Path        string `json:"path,omitempty"`
	GatewayID   string `json:"gatewayId,omitempty"`
}

type CancelDeploymentRequest struct {
	Reason string `json:"reason,omitempty"`
}

type DeploymentPod struct {
	Name     string `json:"name"`
	Phase    string `json:"phase"`
	Ready    bool   `json:"ready"`
	Restarts int32  `json:"restarts"`
	Reason   string `json:"reason,omitempty"`
	Image    string `json:"image,omitempty"`
	Node     string `json:"node,omitempty"`
}

type DeploymentStatusView struct {
	ServiceName     string             `json:"serviceName,omitempty"`
	Namespace       string             `json:"namespace,omitempty"`
	Pods            []DeploymentPod    `json:"pods,omitempty"`
	PodsUnavailable bool               `json:"podsUnavailable,omitempty"`
	DeploymentID    string             `json:"deploymentId"`
	Status          string             `json:"status"`
	Phases          []DeploymentPhase  `json:"phases,omitempty"`
	Failure         *DeploymentFailure `json:"failure,omitempty"`
	Replicas        map[string]any     `json:"replicas,omitempty"`
	Health          string             `json:"health,omitempty"`
	ObservedAt      time.Time          `json:"observedAt"`
}

type DeploymentEvent struct {
	ID         string    `json:"id"`
	Sequence   int64     `json:"sequence"`
	Phase      string    `json:"phase,omitempty"`
	Severity   string    `json:"severity"`
	Message    string    `json:"message"`
	OccurredAt time.Time `json:"occurredAt"`
}

type DeploymentDiffChange struct {
	Path      string `json:"path"`
	Change    string `json:"change"`
	Before    string `json:"before,omitempty"`
	After     string `json:"after,omitempty"`
	Sensitive bool   `json:"sensitive"`
}

type DeploymentDiff struct {
	FromDeploymentID string                 `json:"fromDeploymentId"`
	ToDeploymentID   string                 `json:"toDeploymentId"`
	Changes          []DeploymentDiffChange `json:"changes"`
}

type ComposeFileSource struct {
	Type         string `json:"type"`
	Content      string `json:"content,omitempty"`
	RepositoryID string `json:"repositoryId,omitempty"`
	Ref          string `json:"ref,omitempty"`
	Path         string `json:"path,omitempty"`
}

type ComposeService struct {
	Name         string        `json:"name"`
	Image        *ImageRef     `json:"image,omitempty"`
	Status       string        `json:"status"`
	Replicas     int           `json:"replicas,omitempty"`
	Ports        []PortMapping `json:"ports,omitempty"`
	ContainerIDs []string      `json:"containerIds,omitempty"`
}

type ComposeProject struct {
	TenantID      string            `json:"tenantId"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	HostID        string            `json:"hostId"`
	AppID         string            `json:"appId,omitempty"`
	Environment   string            `json:"environment,omitempty"`
	Status        string            `json:"status"`
	File          ComposeFileSource `json:"file"`
	Services      []ComposeService  `json:"services,omitempty"`
	Revision      int64             `json:"revision"`
	LastOperation *AsyncOperation   `json:"lastOperation,omitempty"`
	Version       int64             `json:"version"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     *time.Time        `json:"updatedAt,omitempty"`
}

type CreateComposeProjectRequest struct {
	Name        string            `json:"name"`
	HostID      string            `json:"hostId"`
	AppID       string            `json:"appId,omitempty"`
	Environment string            `json:"environment,omitempty"`
	File        ComposeFileSource `json:"file"`
}

type ComposeDeployRequest struct {
	Revision   *int64   `json:"revision,omitempty"`
	PullImages *bool    `json:"pullImages,omitempty"`
	Services   []string `json:"services,omitempty"`
}

type ComposeUpRequest struct {
	Services      []string `json:"services,omitempty"`
	ForceRecreate *bool    `json:"forceRecreate,omitempty"`
}

type ComposeDownRequest struct {
	RemoveVolumes            *bool  `json:"removeVolumes,omitempty"`
	VolumeDeletionApprovalID string `json:"volumeDeletionApprovalId,omitempty"`
	RemoveOrphans            *bool  `json:"removeOrphans,omitempty"`
}

type ComposeRestartRequest struct {
	Services       []string `json:"services,omitempty"`
	TimeoutSeconds *int     `json:"timeoutSeconds,omitempty"`
}

type ComposeValidationIssue struct {
	Path     string `json:"path"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

type ComposeValidationResult struct {
	Valid  bool                     `json:"valid"`
	Issues []ComposeValidationIssue `json:"issues"`
}

type ComposeConfig struct {
	ProjectID    string   `json:"projectId"`
	Revision     int64    `json:"revision"`
	Format       string   `json:"format"`
	Content      string   `json:"content"`
	RedactedKeys []string `json:"redactedKeys"`
}

type ListPage[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}

type AppListFilter struct {
	TenantID  string
	Status    string
	OwnerTeam string
	LastID    string
	Limit     int
}

type AppDeployFilter struct {
	TenantID    string
	AppID       string
	Environment string
	Status      string
	LastID      string
	Limit       int
}

type ComposeListFilter struct {
	TenantID string
	HostID   string
	AppID    string
	Status   string
	LastID   string
	Limit    int
}

type AppActivityFilter struct {
	TenantID string
	AppID    string
	ActType  string
	Env      string
	Limit    int
	LastID   string
}

type BuildListFilter struct {
	TenantID string
	AppID    string
	Status   string
	LastID   string
	Limit    int
}

type ResourceLogFilter struct {
	TenantID string
	Kind     string
	ResID    string
	Stage    string
	AfterSeq int64
	Limit    int
	Newest   bool
}
