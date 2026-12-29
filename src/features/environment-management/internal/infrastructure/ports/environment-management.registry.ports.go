/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT REGISTRY PORTS (V.3 role 10)

 1. Role:
    - Defines outbound repository, control-plane, clock, and ID generator ports for
    EnvironmentClass, EnvironmentType, Environment, EphemeralPreview, CrossEnvFlow,
    Promotion, AccessRequest, OperationLedger, Outbox, Terraform PR/CI, and GCP posture.
 2. Invariants:
    - Zero concrete adapter imports; zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

type ClockPort interface {
	Now() time.Time
}

type IDGeneratorPort interface {
	NewID() string
}

type EnvironmentRegistryRepositoryPort interface {
	UpsertEnvClass(ctx context.Context, c contracts.EnvironmentClass) error
	GetEnvClass(ctx context.Context, idOrName string) (contracts.EnvironmentClass, error)
	ListEnvClasses(ctx context.Context) ([]contracts.EnvironmentClass, error)
	PageEnvClasses(ctx context.Context, lastID string, limit int) ([]contracts.EnvironmentClass, error)

	UpsertEnvType(ctx context.Context, t contracts.EnvironmentType) error
	GetEnvType(ctx context.Context, idOrName string) (contracts.EnvironmentType, error)
	ListEnvTypes(ctx context.Context) ([]contracts.EnvironmentType, error)
	PageEnvTypes(ctx context.Context, lastID string, limit int) ([]contracts.EnvironmentType, error)

	SaveEnvironment(ctx context.Context, env contracts.Environment) error
	CreateEnvironmentWithQuota(ctx context.Context, env contracts.Environment, maxQuota int) error
	UpdateEnvironmentVersioned(ctx context.Context, env contracts.Environment, expectedVersion int) error
	GetEnvironment(ctx context.Context, envUID string) (contracts.Environment, error)
	ListEnvironments(ctx context.Context, tenantRef string) ([]contracts.Environment, error)
	PageEnvironments(ctx context.Context, tenantRef string, lastID string, limit int) ([]contracts.Environment, error)
	CountActiveEnvironmentsByTenantClass(ctx context.Context, tenantRef, classRef string) (int, error)

	IsProjectIDRetired(ctx context.Context, projectID string) (bool, error)
	RetireProjectID(ctx context.Context, projectID string, retiredAt time.Time) error

	SavePreview(ctx context.Context, p contracts.EphemeralPreview) error
	GetPreview(ctx context.Context, id string) (contracts.EphemeralPreview, error)
	GetPreviewByKey(ctx context.Context, tenantRef, appRef, prRef string) (contracts.EphemeralPreview, error)
	CountActivePreviewsByTenant(ctx context.Context, tenantRef string) (int, error)
	ListExpiredPreviews(ctx context.Context, now time.Time) ([]contracts.EphemeralPreview, error)

	SaveFlow(ctx context.Context, f contracts.CrossEnvFlow) error
	GetFlow(ctx context.Context, id string) (contracts.CrossEnvFlow, error)
	ListFlowsByEnv(ctx context.Context, envUID string) ([]contracts.CrossEnvFlow, error)
	PageFlowsByEnv(ctx context.Context, envUID string, lastID string, limit int) ([]contracts.CrossEnvFlow, error)
	ListExpiringFlows(ctx context.Context, warnBefore time.Time) ([]contracts.CrossEnvFlow, error)
	ListDryRunFlowsReadyToPromote(ctx context.Context, now time.Time) ([]contracts.CrossEnvFlow, error)
	ListActiveFlows(ctx context.Context) ([]contracts.CrossEnvFlow, error)

	AllocateRegionCIDR(ctx context.Context, tenantRef, classRef, region, envUID string) (string, error)

	SavePromotion(ctx context.Context, p contracts.Promotion) error
	GetPromotion(ctx context.Context, id string) (contracts.Promotion, error)

	SaveAccessRequest(ctx context.Context, a contracts.AccessRequest) error
	GetAccessRequest(ctx context.Context, id string) (contracts.AccessRequest, error)
	ListAccessRequestsByEnv(ctx context.Context, envUID string) ([]contracts.AccessRequest, error)
	PageAccessRequestsByEnv(ctx context.Context, envUID string, lastID string, limit int) ([]contracts.AccessRequest, error)

	SaveOperation(ctx context.Context, op contracts.OperationLedgerEntry) error
	GetOperationByKey(ctx context.Context, idempotencyKey string) (contracts.OperationLedgerEntry, error)

	AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error
	ListOutbox(ctx context.Context) ([]contracts.OutboxEvent, error)
	GetOutbox(ctx context.Context, tenantRef, id string) (contracts.OutboxEvent, error)
}

type ControlPlanePort interface {
	ExchangeSTSToken(ctx context.Context, audience, subjectToken string) (string, error)
	ImpersonateServiceAccount(ctx context.Context, authToken, saEmail string, lifetimeSeconds int64) (string, error)
	VerifyPosture(ctx context.Context, projectID, accessPolicy, perimeter string) (contracts.PostureCheckInput, error)
	AuditProject(ctx context.Context, projectID, expectedFolder, expectedBilling string) (contracts.AdoptionAuditInput, error)
	CommitTerraformAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error)
	TriggerTerraformDrift(ctx context.Context, stackName string) (contracts.TerraformDriftResult, error)
	ApplyFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error
	StageDryRunFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error
	CheckDryRunViolations(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) (bool, error)
	RevokeFlowControls(ctx context.Context, flow contracts.CrossEnvFlow, perimeterID string) error
	ExecuteStep(ctx context.Context, targetID, stepID string) error
	ExecuteTerraformPlanStep(ctx context.Context, targetID, mode string) (string, error)
	ExecuteStepWithPlan(ctx context.Context, targetID, stepID, planHash string) error
	EnsureRegionalKMSAndCluster(ctx context.Context, projectID, region, envUID, subnetCIDR string) (string, error)
	CleanupPreviewEdgeResources(ctx context.Context, preview contracts.EphemeralPreview) error
	RetireEnvironmentResources(ctx context.Context, env contracts.Environment) error
	BootstrapGCPControlPlane(ctx context.Context, req contracts.BootstrapGCPRequest) (contracts.BootstrapGCPResult, error)
	PublishAlertEvent(ctx context.Context, ev contracts.OutboxEvent) error
	RequestPAMGrant(ctx context.Context, envUID string, req contracts.CreateAccessRequest) error
}

type TenantBillingPort interface {
	ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error)
	UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error
}

type ArtifactAttestationPort interface {
	VerifyArtifactForPromotion(ctx context.Context, tenantID, digest, targetClass string) (bool, string, error)
}

type GitHostPort interface {
	CommitAndOpenPR(ctx context.Context, stackName, branchName, renderedJSON string) (string, error)
}

type EdgeSettingsStore interface {
	LoadEdgeSettings(ctx context.Context, tenantRef string) (contracts.EdgeSettings, error)
	SaveEdgeSettings(ctx context.Context, tenantRef, actor string, settings contracts.EdgeSettings) error
}
