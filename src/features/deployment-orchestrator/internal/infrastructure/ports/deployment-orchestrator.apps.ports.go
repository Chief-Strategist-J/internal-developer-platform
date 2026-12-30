/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS, BUILDS & COMPOSE PORTS (V.3 role 08)

 1. Role:
    - Outbound repository and cross-feature ports for Applications, Environments, Builds,
    Application Deployments, Compose Projects, Docker runtime execution, and Audit emission.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

type OutboxEvent struct {
	ID          string
	AggregateID string
	EventType   string
	Payload     map[string]any
}

type AppCatalogRepositoryPort interface {
	CreateApplication(ctx context.Context, app contracts.Application, evt OutboxEvent) (contracts.Application, error)
	GetApplicationByID(ctx context.Context, tenantID, appID string) (contracts.Application, error)
	ListApplications(ctx context.Context, filter contracts.AppListFilter) ([]contracts.Application, error)
	UpdateApplication(ctx context.Context, app contracts.Application, expectedVersion int64, evt OutboxEvent) (contracts.Application, error)
	MarkApplicationDeleting(ctx context.Context, app contracts.Application, expectedVersion int64, op contracts.AsyncOperation, evt OutboxEvent) (contracts.AsyncOperation, error)
	IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error)
	ListAppEnvironments(ctx context.Context, tenantID, appID string, limit int, lastName string) ([]contracts.AppEnvironment, error)
	GetAppEnvironment(ctx context.Context, tenantID, appID, envName string) (contracts.AppEnvironment, error)
	CreateAppEnvironment(ctx context.Context, env contracts.AppEnvironment, evt OutboxEvent) (contracts.AppEnvironment, error)
	ListAppStorage(ctx context.Context, tenantID, appID string) ([]contracts.AppStorageVolume, error)
	ListAppActivity(ctx context.Context, f contracts.AppActivityFilter) ([]contracts.ApplicationActivityEntry, error)
	CreateBuild(ctx context.Context, build contracts.Build, evt OutboxEvent) (contracts.Build, error)
	GetBuildByID(ctx context.Context, tenantID, buildID string) (contracts.Build, error)
	ListBuildsByApp(ctx context.Context, f contracts.BuildListFilter) ([]contracts.Build, error)
	CancelBuild(ctx context.Context, tenantID, buildID string, op contracts.AsyncOperation, evt OutboxEvent) (contracts.AsyncOperation, error)
	ListBuildLogs(ctx context.Context, f contracts.ResourceLogFilter) ([]contracts.LogLine, error)
	ListBuildArtifacts(ctx context.Context, tenantID, buildID, lastID string, limit int) ([]contracts.BuildArtifact, error)
	CreateAppDeployment(ctx context.Context, dep contracts.ApplicationDeployment, op contracts.AsyncOperation, evt OutboxEvent) (contracts.AsyncOperation, error)
	GetAppDeploymentByID(ctx context.Context, tenantID, depID string) (contracts.ApplicationDeployment, error)
	GetLatestReadyAppDeployment(ctx context.Context, tenantID, appID, envName string) (contracts.ApplicationDeployment, bool, error)
	ListAppDeployments(ctx context.Context, filter contracts.AppDeployFilter) ([]contracts.ApplicationDeployment, error)
	ListAwaitingApproval(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.ApplicationDeployment, error)
	DecideAppDeployment(ctx context.Context, dep contracts.ApplicationDeployment, actorID string, evt OutboxEvent) error
	CancelAppDeployment(ctx context.Context, tenantID, depID string, op contracts.AsyncOperation, evt OutboxEvent) (contracts.AsyncOperation, error)
	ListDeploymentLogs(ctx context.Context, tenantID, depID string, afterSeq int64, limit int) ([]contracts.LogLine, error)
	ListDeploymentEvents(ctx context.Context, tenantID, depID string, lastSeq int64, limit int) ([]contracts.DeploymentEvent, error)
	CreateComposeProject(ctx context.Context, proj contracts.ComposeProject, evt OutboxEvent) (contracts.ComposeProject, error)
	GetComposeProjectByID(ctx context.Context, tenantID, projectID string) (contracts.ComposeProject, error)
	ListComposeProjects(ctx context.Context, filter contracts.ComposeListFilter) ([]contracts.ComposeProject, error)
	RecordComposeOperation(ctx context.Context, proj contracts.ComposeProject, op contracts.AsyncOperation, evt OutboxEvent) (contracts.AsyncOperation, error)
	ListComposeLogs(ctx context.Context, tenantID, projectID, serviceName string, tail int) ([]contracts.LogLine, error)
	ResolveAppName(ctx context.Context, tenantID, appID string) (string, bool, error)
	FindAppIDByName(ctx context.Context, tenantID, name string) (string, bool, error)
}

type ExecutableDeployment struct {
	TenantID   string
	ID         string
	Superseded bool
	Expired    bool
}

type AppExecutionRepositoryPort interface {
	ListExecutableAppDeployments(ctx context.Context, deadlineSeconds, limit int) ([]ExecutableDeployment, error)
	ClaimAppDeployment(ctx context.Context, tenantID, depID string, leaseSeconds int) (bool, error)
	SaveAppDeploymentProgress(ctx context.Context, dep contracts.ApplicationDeployment, evt OutboxEvent) error
	GetAppDeploymentNetwork(ctx context.Context, tenantID, depID string) (*contracts.DeploymentNetwork, error)
}

type AppNetworkPort interface {
	PublishAppNetwork(ctx context.Context, publication contracts.AppNetworkPublication) (string, error)
	PublishServiceHost(ctx context.Context, publication contracts.ServicePublication) (string, error)
	UnpublishServiceHost(ctx context.Context, publication contracts.ServicePublication) error
}

type AutoscalerPort interface {
	ApplyAutoscaler(ctx context.Context, req contracts.DeployRequest, spec contracts.AutoscalerSpec) error
	WorkloadExists(ctx context.Context, req contracts.DeployRequest) (bool, error)
}

type AppWorkloadPort interface {
	ApplyAppWorkload(ctx context.Context, req contracts.DeployRequest) error
	LookupWorkload(ctx context.Context, req contracts.DeployRequest) (string, bool, error)
	ObserveRollout(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
	ListWorkloadPods(ctx context.Context, req contracts.DeployRequest) ([]contracts.DeploymentPod, error)
	AwaitRollout(ctx context.Context, req contracts.DeployRequest, interval time.Duration) error
}

type DockerContainerWorkload struct {
	HostID        string
	ContainerID   string
	Name          string
	Image         string
	State         string
	AppID         string
	ComposeProjID string
}

type DockerRuntimePort interface {
	ListAllDockerWorkloads(ctx context.Context, tenantID string) ([]DockerContainerWorkload, error)
	HostExists(ctx context.Context, tenantID, hostID string) (bool, error)
	DeployAppToDocker(ctx context.Context, tenantID string, dep contracts.ApplicationDeployment) error
	ExecuteComposeAction(ctx context.Context, tenantID string, proj contracts.ComposeProject, action string, services []string) error
	ListComposeContainers(ctx context.Context, tenantID, projectID string) ([]contracts.ComposeService, error)
	StreamComposeLogs(ctx context.Context, tenantID, hostID, serviceName string, tail int) ([]contracts.LogLine, error)
}

type AppSourceFileResult struct {
	Content   string
	CommitSHA string
}

type AppSourceControlPort interface {
	FetchFileFromRepo(ctx context.Context, tenantID, repoID, ref, path string) (AppSourceFileResult, error)
}

type RegistryLookupPort interface {
	RegistryExists(ctx context.Context, tenantID, registryID string) (bool, error)
}

type AppAuditPort interface {
	RecordAuditAction(ctx context.Context, tenantID, actorID, action, resourceID string)
}
