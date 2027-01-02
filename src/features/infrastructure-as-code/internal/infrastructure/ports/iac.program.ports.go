/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM OUTBOUND PORTS (V.3 role 08)

 1. Role:
    - Outbound repository, cloud connection validator, and policy check ports for the IaC Terraform program.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/shared/types"
)

type ProgramOutboxEvent struct {
	ID          string
	AggregateID string
	EventType   string
	Payload     map[string]any
	At          time.Time
}

type DeleteInfraTargetInput struct {
	TenantID    string
	AppID       string
	TargetID    string
	ExpectedVer int64
	Event       ProgramOutboxEvent
}

type ProgramRepositoryPort interface {
	types.OwnershipSource
	CreateConnection(ctx context.Context, c contracts.CloudConnection, evt ProgramOutboxEvent) (contracts.CloudConnection, error)
	GetConnection(ctx context.Context, tenantID, connID string) (contracts.CloudConnection, error)
	ListConnections(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.CloudConnection, error)
	UpdateConnection(ctx context.Context, c contracts.CloudConnection, expectedVer int64, evt ProgramOutboxEvent) (contracts.CloudConnection, error)
	ListModules(ctx context.Context, tenantID, provider, lastID string, limit int) ([]contracts.TerraformModuleRecord, error)
	GetModule(ctx context.Context, tenantID, modID string) (contracts.TerraformModuleRecord, error)
	CreateTemplate(ctx context.Context, tpl contracts.InfrastructureTemplate, ver contracts.TemplateVersionRecord, evt ProgramOutboxEvent) (contracts.InfrastructureTemplate, error)
	ListTemplates(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.InfrastructureTemplate, error)
	GetTemplate(ctx context.Context, tenantID, tplID string) (contracts.InfrastructureTemplate, error)
	UpdateTemplate(ctx context.Context, tpl contracts.InfrastructureTemplate, expectedVer int64, evt ProgramOutboxEvent) (contracts.InfrastructureTemplate, error)
	CreateProject(ctx context.Context, p contracts.InfrastructureProject, evt ProgramOutboxEvent) (contracts.InfrastructureProject, error)
	ListProjects(ctx context.Context, tenantID, status, lastID string, limit int) ([]contracts.InfrastructureProject, error)
	GetProject(ctx context.Context, tenantID, projID string) (contracts.InfrastructureProject, error)
	UpdateProject(ctx context.Context, p contracts.InfrastructureProject, expectedVer int64, evt ProgramOutboxEvent) (contracts.InfrastructureProject, error)
	CreateEnvironment(ctx context.Context, e contracts.InfrastructureEnvironment, evt ProgramOutboxEvent) (contracts.InfrastructureEnvironment, error)
	ListEnvironments(ctx context.Context, tenantID, projID, lastID string, limit int) ([]contracts.InfrastructureEnvironment, error)
	GetEnvironment(ctx context.Context, tenantID, envID string) (contracts.InfrastructureEnvironment, error)
	CreateWorkspace(ctx context.Context, ws contracts.TerraformWorkspace, evt ProgramOutboxEvent) (contracts.TerraformWorkspace, error)
	ListWorkspaces(ctx context.Context, tenantID string, f contracts.WorkspaceListFilter) ([]contracts.TerraformWorkspace, error)
	GetWorkspace(ctx context.Context, tenantID, wsID string) (contracts.TerraformWorkspace, error)
	UpdateWorkspace(ctx context.Context, ws contracts.TerraformWorkspace, expectedVer int64, evt ProgramOutboxEvent) (contracts.TerraformWorkspace, error)
	ListWorkspaceVariables(ctx context.Context, tenantID, wsID string) ([]contracts.WorkspaceVariable, error)
	PutWorkspaceVariables(ctx context.Context, tenantID, wsID string, vars []contracts.WorkspaceVariable, evt ProgramOutboxEvent) ([]contracts.WorkspaceVariable, error)
	DeleteWorkspaceVariable(ctx context.Context, tenantID, wsID, key string, evt ProgramOutboxEvent) error
	CreatePlan(ctx context.Context, plan contracts.TerraformPlan, changes []contracts.TerraformPlanChange, evt ProgramOutboxEvent) (contracts.TerraformPlan, error)
	GetPlan(ctx context.Context, tenantID, planID string) (contracts.TerraformPlan, error)
	UpdatePlan(ctx context.Context, plan contracts.TerraformPlan, expectedVer int64, evt ProgramOutboxEvent) (contracts.TerraformPlan, error)
	ListPlanChanges(ctx context.Context, tenantID, planID string) ([]contracts.TerraformPlanChange, error)
	CreateProgramRun(ctx context.Context, run contracts.TerraformProgramRun, evt ProgramOutboxEvent) (contracts.TerraformProgramRun, error)
	GetProgramRun(ctx context.Context, tenantID, runID string) (contracts.TerraformProgramRun, error)
	UpdateProgramRun(ctx context.Context, run contracts.TerraformProgramRun, evt ProgramOutboxEvent) (contracts.TerraformProgramRun, error)
	ListProjectRuns(ctx context.Context, tenantID, projID string) ([]contracts.TerraformProgramRun, error)
	ListDriftReports(ctx context.Context, tenantID, wsID, lastID string, limit int) ([]contracts.DriftReportRecord, error)
	GetDriftReport(ctx context.Context, tenantID, reportID string) (contracts.DriftReportRecord, error)
	CreateDriftReport(ctx context.Context, rep contracts.DriftReportRecord, evt ProgramOutboxEvent) (contracts.DriftReportRecord, error)
	CreateInfraTarget(ctx context.Context, tgt contracts.InfrastructureTarget, evt ProgramOutboxEvent) (contracts.InfrastructureTarget, error)
	ListInfraTargets(ctx context.Context, tenantID, appID, lastID string, limit int) ([]contracts.InfrastructureTarget, error)
	GetInfraTarget(ctx context.Context, tenantID, appID, targetID string) (contracts.InfrastructureTarget, error)
	DeleteInfraTarget(ctx context.Context, in DeleteInfraTargetInput) error
}

type CloudConnectionVerifierPort interface {
	ValidateConnection(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudIdentityView, error)
	PrivateRanges() []string
	Session(ctx context.Context, conn contracts.CloudConnection) (contracts.CloudSession, error)
	TrustSetup(ctx context.Context) ([]contracts.TrustSetup, error)
}

type TFPlanPolicyCheckPort interface {
	CheckPlanPolicies(ctx context.Context, tenantID, planID string) (status string, findings []any, err error)
}
