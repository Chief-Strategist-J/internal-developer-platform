/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports DeploymentOrchestratorModule, BuildModule, ModuleDeps, and consumer bridge ports.
    - Internal services, adapters, and ports stay behind internal/.
 2. Invariants:
    - Zero inline comments below this header.
*/
package deploymentorchestrator

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

type SecurityGateRequest struct {
	TenantID        string
	Namespace       string
	ImageRepository string
	ImageDigest     string
	Exposure        string
}

type SecurityGateFinding struct {
	ID               string
	Package          string
	InstalledVersion string
	FixedVersion     string
	Severity         string
	HasFix           bool
}

type SecurityGateResult struct {
	Admitted    bool
	ScanStatus  string
	BlockReason string
	Violations  []string
	Findings    []SecurityGateFinding
}

type SecurityGateBridge interface {
	AssessWorkloadImage(ctx context.Context, req SecurityGateRequest) (SecurityGateResult, error)
}

type PolicyGateRequest struct {
	TenantID     string
	Namespace    string
	WorkloadName string
	ResourceJSON string
}

type PolicyGateResult struct {
	Allowed     bool
	ExceptionID string
	BlockReason string
}

type PolicyGateBridge interface {
	CheckWorkloadPolicy(ctx context.Context, req PolicyGateRequest) (PolicyGateResult, error)
}

type IdentityGateRequest struct {
	TenantID          string
	SessionID         string
	Environment       string
	ServiceName       string
	RepositoryID      string
	Ref               string
	AgentID           string
	DelegatingSubject string
}

type IdentityGateResult struct {
	Allowed    bool
	DenyReason string
}

type IdentityGateBridge interface {
	VerifyCallerAuthorization(ctx context.Context, req IdentityGateRequest) (IdentityGateResult, error)
}

type EcosystemStageReport struct {
	Module  string
	Allowed bool
	Status  string
	Message string
}

type EcosystemRequest struct {
	TenantID    string
	Namespace   string
	ServiceName string
	Environment string
	Replicas    int32
	RunID       string
	TargetSHA   string
}

type EcosystemBridge interface {
	EvaluatePreDeployGovernance(ctx context.Context, req EcosystemRequest) ([]EcosystemStageReport, string, error)
	EvaluatePostDeployGovernance(ctx context.Context, req EcosystemRequest) ([]EcosystemStageReport, error)
}

type StrategyPlan struct {
	ID           string
	Name         string
	StrategyType string
	Strategy     string
	Replicas     int
}

type StrategyPlanBridge interface {
	GetPlan(ctx context.Context, tenantID, planID string) (StrategyPlan, bool, error)
}

type DeployRunSummary struct {
	RunID           string
	ServiceName     string
	Environment     string
	Namespace       string
	ImageRepository string
	ImageDigest     string
	CommitSHA       string
	Ref             string
	Status          string
}

type DeployRunProvider interface {
	GetRunSummary(ctx context.Context, tenantID, runID string) (DeployRunSummary, bool, error)
	PreviousReadyRun(ctx context.Context, tenantID, runID string) (DeployRunSummary, bool, error)
}

type AppCatalogSummary struct {
	ID          string
	Name        string
	DisplayName string
	Status      string
}

type AppCatalogBridgeProvider interface {
	GetApplicationSummary(ctx context.Context, tenantID, appID string) (AppCatalogSummary, bool, error)
	GetEnvironmentTarget(ctx context.Context, tenantID, appID, envName string) (targetType, targetID, namespace string, ok bool, err error)
}

type RegistryUsageProvider interface {
	IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error)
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

type DockerDeployContainerInput struct {
	TenantID  string
	ActorID   string
	HostID    string
	Name      string
	ImageRepo string
	ImageTag  string
	Digest    string
	Command   []string
	Labels    map[string]string
}

type DockerLogLineItem struct {
	Sequence  int64
	Timestamp time.Time
	Stream    string
	Source    string
	Message   string
}

type DockerContainerActionInput struct {
	TenantID    string
	ActorID     string
	HostID      string
	ContainerID string
	Action      string
}

type DockerRuntimeBridge interface {
	ListAllDockerWorkloads(ctx context.Context, tenantID string) ([]DockerContainerWorkload, error)
	HostExists(ctx context.Context, tenantID, hostID string) (bool, error)
	DeployAppContainer(ctx context.Context, req DockerDeployContainerInput) error
	ExecuteContainerAction(ctx context.Context, req DockerContainerActionInput) error
	StreamContainerLogs(ctx context.Context, tenantID, hostID, containerID string, tail int) ([]DockerLogLineItem, error)
}

type AppSourceBridge interface {
	FetchFileFromRepo(ctx context.Context, tenantID, repoID, ref, path string) (content string, commitSHA string, err error)
}

type RegistryLookupBridge interface {
	RegistryExists(ctx context.Context, tenantID, registryID string) (bool, error)
}

type AppAuditBridge interface {
	RecordAuditAction(ctx context.Context, tenantID, actorID, action, resourceID string)
}

func NewModule(deps ModuleDeps) *DeploymentOrchestratorModule {
	return BuildModule(deps)
}

type DecisionMember = contracts.Member

type MemberDirectoryBridge interface {
	ListMembers(ctx context.Context, tenantID, cursor string, limit int) ([]DecisionMember, error)
	MembersByID(ctx context.Context, tenantID string, ids []string) ([]DecisionMember, error)
}
