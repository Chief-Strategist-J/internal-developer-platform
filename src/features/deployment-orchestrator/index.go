/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports DeploymentOrchestratorModule, BuildModule, ModuleDeps, and consumer bridge ports.
    - Internal services, adapters, and ports stay behind internal/.
 2. Invariants:
    - Zero inline comments below this header.
*/
package deploymentorchestrator

import "context"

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

func NewModule(deps ModuleDeps) *DeploymentOrchestratorModule {
	return BuildModule(deps)
}
