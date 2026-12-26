/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC TERRAFORM & CLOUD PROGRAM CONTRACTS (V.3 role 04, AP-72)

 1. Role:
    - Request/response models for regions, cloud connections, templates, modules, projects,
    environments, workspaces, plans, runs, drift reports, and infrastructure targets.
 2. Invariants:
    - Write-only secrets never returned; zero inline comments below header.
*/
package contracts

import "time"

type ProgramListPage[T any] struct {
	Items     []T  `json:"items"`
	Truncated bool `json:"truncated"`
	Partial   bool `json:"partial"`
}

type RegionEntry struct {
	Provider string `json:"provider"`
	Region   string `json:"region"`
	Name     string `json:"name"`
	Status   string `json:"status"`
}

type RegionsCatalog struct {
	Regions []RegionEntry `json:"regions"`
}

type CloudIdentityView struct {
	ConnectionID  string `json:"connectionId"`
	Provider      string `json:"provider"`
	Principal     string `json:"principal"`
	AccountOrProj string `json:"accountOrProjectId"`
	Verified      bool   `json:"verified"`
	VerifiedAt    string `json:"verifiedAt"`
}

type CloudQuotaItem struct {
	Service string `json:"service"`
	Metric  string `json:"metric"`
	Used    int64  `json:"used"`
	Limit   int64  `json:"limit"`
	Region  string `json:"region"`
}

type CloudServiceItem struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Region  string `json:"region,omitempty"`
}

type CloudConnection struct {
	TenantID            string             `json:"tenantId"`
	ConnectionID        string             `json:"connectionId"`
	Name                string             `json:"name"`
	Provider            string             `json:"provider"`
	AuthType            string             `json:"authType"`
	Status              string             `json:"status"`
	AccountID           string             `json:"accountId,omitempty"`
	RoleARN             string             `json:"roleArn,omitempty"`
	ExternalIDReference string             `json:"externalIdReference,omitempty"`
	ProjectID           string             `json:"projectId,omitempty"`
	ServiceAccount      string             `json:"serviceAccount,omitempty"`
	CredentialReference string             `json:"credentialReference,omitempty"`
	AzureTenantID       string             `json:"azureTenantId,omitempty"`
	ClientID            string             `json:"clientId,omitempty"`
	SubscriptionID      string             `json:"subscriptionId,omitempty"`
	BaseURL             string             `json:"baseUrl,omitempty"`
	HealthPath          string             `json:"healthPath,omitempty"`
	AllowedPrivateCIDR  string             `json:"allowedPrivateCidr,omitempty"`
	CreatedBy           string             `json:"createdBy,omitempty"`
	ChangedBy           string             `json:"changedBy,omitempty"`
	ApprovedBy          string             `json:"approvedBy,omitempty"`
	ApprovedAt          *time.Time         `json:"approvedAt,omitempty"`
	DefaultRegion       string             `json:"defaultRegion"`
	AllowedRegions      []string           `json:"allowedRegions"`
	Identity            *CloudIdentityView `json:"identity,omitempty"`
	Version             int64              `json:"version"`
	CreatedAt           time.Time          `json:"createdAt"`
	UpdatedAt           time.Time          `json:"updatedAt"`
}

type CreateCloudConnectionRequest struct {
	Name                string   `json:"name"`
	Provider            string   `json:"provider"`
	AuthType            string   `json:"authType"`
	AccountID           string   `json:"accountId,omitempty"`
	RoleARN             string   `json:"roleArn,omitempty"`
	ExternalIDReference string   `json:"externalIdReference,omitempty"`
	ProjectID           string   `json:"projectId,omitempty"`
	ServiceAccount      string   `json:"serviceAccount,omitempty"`
	CredentialReference string   `json:"credentialReference,omitempty"`
	AzureTenantID       string   `json:"azureTenantId,omitempty"`
	ClientID            string   `json:"clientId,omitempty"`
	SubscriptionID      string   `json:"subscriptionId,omitempty"`
	BaseURL             string   `json:"baseUrl,omitempty"`
	HealthPath          string   `json:"healthPath,omitempty"`
	AllowedPrivateCIDR  string   `json:"allowedPrivateCidr,omitempty"`
	DefaultRegion       string   `json:"defaultRegion"`
	AllowedRegions      []string `json:"allowedRegions"`
}

type UpdateCloudConnectionRequest struct {
	Name                *string  `json:"name,omitempty"`
	DefaultRegion       *string  `json:"defaultRegion,omitempty"`
	AllowedRegions      []string `json:"allowedRegions,omitempty"`
	RoleARN             *string  `json:"roleArn,omitempty"`
	ExternalIDReference *string  `json:"externalIdReference,omitempty"`
	ServiceAccount      *string  `json:"serviceAccount,omitempty"`
	CredentialReference *string  `json:"credentialReference,omitempty"`
	AzureTenantID       *string  `json:"azureTenantId,omitempty"`
	ClientID            *string  `json:"clientId,omitempty"`
	SubscriptionID      *string  `json:"subscriptionId,omitempty"`
	BaseURL             *string  `json:"baseUrl,omitempty"`
	HealthPath          *string  `json:"healthPath,omitempty"`
	AllowedPrivateCIDR  *string  `json:"allowedPrivateCidr,omitempty"`
}

type TerraformModuleRecord struct {
	TenantID      string    `json:"tenantId,omitempty"`
	ModuleID      string    `json:"moduleId"`
	Name          string    `json:"name"`
	Provider      string    `json:"provider"`
	Kind          string    `json:"kind"`
	Source        string    `json:"source"`
	Description   string    `json:"description"`
	Status        string    `json:"status"`
	LatestVersion string    `json:"latestVersion,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type TerraformModuleVersionRecord struct {
	ModuleID  string    `json:"moduleId"`
	Version   string    `json:"version"`
	Status    string    `json:"status"`
	Changelog string    `json:"changelog,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

type InfrastructureTemplate struct {
	TenantID       string    `json:"tenantId,omitempty"`
	TemplateID     string    `json:"templateId"`
	TenantScope    string    `json:"tenantScope"`
	Name           string    `json:"name"`
	DisplayName    string    `json:"displayName"`
	Description    string    `json:"description"`
	Provider       string    `json:"provider"`
	Kind           string    `json:"kind"`
	ModuleID       string    `json:"moduleId"`
	Status         string    `json:"status"`
	DefaultVersion string    `json:"defaultVersion,omitempty"`
	LatestVersion  string    `json:"latestVersion,omitempty"`
	Labels         []string  `json:"labels"`
	Version        int64     `json:"version"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type CreateTemplateRequest struct {
	Name          string   `json:"name"`
	DisplayName   string   `json:"displayName"`
	Description   string   `json:"description"`
	Provider      string   `json:"provider"`
	Kind          string   `json:"kind"`
	ModuleID      string   `json:"moduleId"`
	ModuleVersion string   `json:"moduleVersion"`
	Labels        []string `json:"labels,omitempty"`
}

type UpdateTemplateRequest struct {
	DisplayName    *string  `json:"displayName,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Status         *string  `json:"status,omitempty"`
	DefaultVersion *string  `json:"defaultVersion,omitempty"`
	Labels         []string `json:"labels,omitempty"`
}

type TemplateVersionRecord struct {
	TenantID                 string         `json:"tenantId,omitempty"`
	TemplateID               string         `json:"templateId"`
	Version                  string         `json:"version"`
	Status                   string         `json:"status"`
	ModuleID                 string         `json:"moduleId"`
	ModuleVersion            string         `json:"moduleVersion"`
	TerraformRequiredVersion string         `json:"terraformRequiredVersion"`
	ProviderRequirements     map[string]any `json:"providerRequirements"`
	Inputs                   []any          `json:"inputs"`
	Outputs                  []any          `json:"outputs"`
	CreatedAt                time.Time      `json:"createdAt"`
}

type ValidateTemplateRequest struct {
	Version   string         `json:"version,omitempty"`
	Variables map[string]any `json:"variables"`
}

type TemplateValidationResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
}

type InfrastructureProject struct {
	TenantID    string     `json:"tenantId"`
	ProjectID   string     `json:"projectId"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description string     `json:"description"`
	OwnerTeam   string     `json:"ownerTeam"`
	CostCenter  string     `json:"costCenter,omitempty"`
	Status      string     `json:"status"`
	Labels      []string   `json:"labels"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	ArchivedAt  *time.Time `json:"archivedAt,omitempty"`
}

type CreateProjectRequest struct {
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Description string   `json:"description,omitempty"`
	OwnerTeam   string   `json:"ownerTeam"`
	CostCenter  string   `json:"costCenter,omitempty"`
	Labels      []string `json:"labels,omitempty"`
}

type UpdateProjectRequest struct {
	Name        *string  `json:"name,omitempty"`
	Description *string  `json:"description,omitempty"`
	OwnerTeam   *string  `json:"ownerTeam,omitempty"`
	CostCenter  *string  `json:"costCenter,omitempty"`
	Labels      []string `json:"labels,omitempty"`
}

type InfrastructureEnvironment struct {
	TenantID                 string    `json:"tenantId"`
	EnvironmentID            string    `json:"environmentId"`
	ProjectID                string    `json:"projectId"`
	Name                     string    `json:"name"`
	Tier                     string    `json:"tier"`
	ConnectionID             string    `json:"connectionId"`
	DefaultRegion            string    `json:"defaultRegion"`
	ApprovalsRequired        bool      `json:"approvalsRequired"`
	EnvironmentManagementUID string    `json:"environmentManagementUid,omitempty"`
	Version                  int64     `json:"version"`
	CreatedAt                time.Time `json:"createdAt"`
	UpdatedAt                time.Time `json:"updatedAt"`
}

type CreateInfraEnvironmentRequest struct {
	Name              string `json:"name"`
	Tier              string `json:"tier"`
	ConnectionID      string `json:"connectionId"`
	DefaultRegion     string `json:"defaultRegion"`
	ApprovalsRequired *bool  `json:"approvalsRequired,omitempty"`
}

type DriftDetectionSpec struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"intervalHours"`
}

type TerraformWorkspace struct {
	TenantID               string             `json:"tenantId"`
	WorkspaceID            string             `json:"workspaceId"`
	ProjectID              string             `json:"projectId"`
	EnvironmentID          string             `json:"environmentId"`
	Name                   string             `json:"name"`
	TemplateID             string             `json:"templateId,omitempty"`
	TemplateVersion        string             `json:"templateVersion,omitempty"`
	RepositoryID           string             `json:"repositoryId,omitempty"`
	Ref                    string             `json:"ref,omitempty"`
	WorkingDir             string             `json:"workingDir,omitempty"`
	ConnectionID           string             `json:"connectionId"`
	Provider               string             `json:"provider"`
	Region                 string             `json:"region"`
	Status                 string             `json:"status"`
	ActiveRunID            string             `json:"activeRunId,omitempty"`
	ConfigurationVersionID string             `json:"configurationVersionId"`
	StateVersion           int                `json:"stateVersion"`
	CurrentPlanID          string             `json:"currentPlanId,omitempty"`
	ReconcileRequired      bool               `json:"reconcileRequired"`
	DriftDetection         DriftDetectionSpec `json:"driftDetection"`
	TerraformVersion       string             `json:"terraformVersion"`
	Labels                 []string           `json:"labels"`
	Version                int64              `json:"version"`
	CreatedAt              time.Time          `json:"createdAt"`
	UpdatedAt              time.Time          `json:"updatedAt"`
	ArchivedAt             *time.Time         `json:"archivedAt,omitempty"`
}

type CreateWorkspaceRequest struct {
	ProjectID       string              `json:"projectId"`
	EnvironmentID   string              `json:"environmentId"`
	Name            string              `json:"name"`
	TemplateID      string              `json:"templateId,omitempty"`
	TemplateVersion string              `json:"templateVersion,omitempty"`
	RepositoryID    string              `json:"repositoryId,omitempty"`
	Ref             string              `json:"ref,omitempty"`
	WorkingDir      string              `json:"workingDir,omitempty"`
	Region          string              `json:"region"`
	Variables       map[string]any      `json:"variables,omitempty"`
	DriftDetection  *DriftDetectionSpec `json:"driftDetection,omitempty"`
	Labels          []string            `json:"labels,omitempty"`
}

type UpdateWorkspaceRequest struct {
	TemplateVersion *string             `json:"templateVersion,omitempty"`
	RepositoryID    *string             `json:"repositoryId,omitempty"`
	Ref             *string             `json:"ref,omitempty"`
	WorkingDir      *string             `json:"workingDir,omitempty"`
	DriftDetection  *DriftDetectionSpec `json:"driftDetection,omitempty"`
	Labels          []string            `json:"labels,omitempty"`
}

type WorkspaceVariable struct {
	TenantID                 string    `json:"tenantId"`
	Key                      string    `json:"key"`
	ValueType                string    `json:"valueType"`
	Sensitive                bool      `json:"sensitive"`
	Value                    string    `json:"value,omitempty"`
	ValueReferenceConfigured bool      `json:"valueReferenceConfigured"`
	Description              string    `json:"description,omitempty"`
	UpdatedAt                time.Time `json:"updatedAt"`
	UpdatedBy                string    `json:"updatedBy"`
}

type WorkspaceVariableInput struct {
	Key         string `json:"key"`
	ValueType   string `json:"valueType"`
	Sensitive   bool   `json:"sensitive"`
	Value       string `json:"value,omitempty"`
	SecretRef   string `json:"secretRef,omitempty"`
	Description string `json:"description,omitempty"`
}

type SetWorkspaceVariablesRequest struct {
	Variables []WorkspaceVariableInput `json:"variables"`
}

type WorkspaceStateMetadata struct {
	TenantID         string    `json:"tenantId"`
	WorkspaceID      string    `json:"workspaceId"`
	StateVersion     int       `json:"stateVersion"`
	Serial           int       `json:"serial"`
	Lineage          string    `json:"lineage"`
	TerraformVersion string    `json:"terraformVersion"`
	ResourceCount    int       `json:"resourceCount"`
	OutputCount      int       `json:"outputCount"`
	SizeBytes        int64     `json:"sizeBytes"`
	ChecksumSHA256   string    `json:"checksumSha256"`
	StoredAt         time.Time `json:"storedAt"`
	LastRunID        string    `json:"lastRunId,omitempty"`
	Locked           bool      `json:"locked"`
	LockedByRunID    string    `json:"lockedByRunId,omitempty"`
}

type TerraformPlanChange struct {
	TenantID      string         `json:"tenantId"`
	ChangeID      string         `json:"changeId"`
	PlanID        string         `json:"planId"`
	Address       string         `json:"address"`
	ResourceType  string         `json:"resourceType"`
	ResourceName  string         `json:"resourceName"`
	ModuleAddress string         `json:"moduleAddress,omitempty"`
	Action        string         `json:"action"`
	Reason        string         `json:"reason,omitempty"`
	Attributes    map[string]any `json:"attributes"`
}

type TerraformPlan struct {
	TenantID           string         `json:"tenantId"`
	PlanID             string         `json:"planId"`
	RunID              string         `json:"runId"`
	WorkspaceID        string         `json:"workspaceId"`
	ProjectID          string         `json:"projectId"`
	Kind               string         `json:"kind"`
	Operation          string         `json:"operation"`
	Status             string         `json:"status"`
	Summary            map[string]int `json:"summary"`
	ApprovalRequired   bool           `json:"approvalRequired"`
	Approval           map[string]any `json:"approval"`
	PolicyCheck        map[string]any `json:"policyCheck"`
	Bindings           []any          `json:"bindings"`
	Destructive        bool           `json:"destructive"`
	CostEstimate       map[string]any `json:"costEstimate,omitempty"`
	ExpiresAt          time.Time      `json:"expiresAt"`
	SupersededByPlanID string         `json:"supersededByPlanId,omitempty"`
	AppliedRunID       string         `json:"appliedRunId,omitempty"`
	RequestedBy        string         `json:"requestedBy"`
	Version            int64          `json:"version"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
}

type CreatePlanBody struct {
	Message   string         `json:"message,omitempty"`
	Variables map[string]any `json:"variables,omitempty"`
}

type ApprovePlanBody struct {
	Comment string `json:"comment,omitempty"`
}

type RejectPlanBody struct {
	Reason string `json:"reason"`
}

type ApplyPlanBody struct {
	Reason string `json:"reason,omitempty"`
}

type WorkspaceListFilter struct {
	ProjectID     string
	EnvironmentID string
	LastID        string
	Limit         int
}

type PlanDecision struct {
	Approve bool
	Reason  string
}

type TerraformProgramRun struct {
	TenantID               string         `json:"tenantId"`
	RunID                  string         `json:"runId"`
	WorkspaceID            string         `json:"workspaceId"`
	ProjectID              string         `json:"projectId"`
	Type                   string         `json:"type"`
	Status                 string         `json:"status"`
	PlanID                 string         `json:"planId,omitempty"`
	ConfigurationVersionID string         `json:"configurationVersionId"`
	StateVersionBefore     *int           `json:"stateVersionBefore,omitempty"`
	StateVersionAfter      *int           `json:"stateVersionAfter,omitempty"`
	Trigger                string         `json:"trigger"`
	InitiatedBy            string         `json:"initiatedBy"`
	Attempt                int            `json:"attempt"`
	RetryOfRunID           string         `json:"retryOfRunId,omitempty"`
	Failure                map[string]any `json:"failure,omitempty"`
	AppliedResourceCount   int            `json:"appliedResourceCount,omitempty"`
	FailedResourceCount    int            `json:"failedResourceCount,omitempty"`
	QueuedAt               time.Time      `json:"queuedAt"`
	StartedAt              *time.Time     `json:"startedAt,omitempty"`
	FinishedAt             *time.Time     `json:"finishedAt,omitempty"`
	CancelRequestedAt      *time.Time     `json:"cancelRequestedAt,omitempty"`
	Version                int64          `json:"version"`
}

type TerraformRunEvent struct {
	TenantID        string    `json:"tenantId"`
	EventID         string    `json:"eventId"`
	RunID           string    `json:"runId"`
	Sequence        int64     `json:"sequence"`
	OccurredAt      time.Time `json:"occurredAt"`
	Type            string    `json:"type"`
	FromStatus      string    `json:"fromStatus,omitempty"`
	ToStatus        string    `json:"toStatus,omitempty"`
	ResourceAddress string    `json:"resourceAddress,omitempty"`
	Message         string    `json:"message"`
}

type TerraformRunLogLine struct {
	Sequence  int64     `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Stream    string    `json:"stream"`
	Message   string    `json:"message"`
}

type DriftReportRecord struct {
	TenantID             string     `json:"tenantId"`
	ReportID             string     `json:"reportId"`
	WorkspaceID          string     `json:"workspaceId"`
	ProjectID            string     `json:"projectId"`
	RunID                string     `json:"runId"`
	Status               string     `json:"status"`
	DetectedAt           time.Time  `json:"detectedAt"`
	DriftedResourceCount int        `json:"driftedResourceCount"`
	Items                []any      `json:"items"`
	ReconcilePlanID      string     `json:"reconcilePlanId,omitempty"`
	ReconciledAt         *time.Time `json:"reconciledAt,omitempty"`
	Version              int64      `json:"version"`
}

type ReconcileDriftBody struct {
	Strategy string `json:"strategy"`
}

type InfrastructureTarget struct {
	TenantID      string    `json:"tenantId"`
	TargetID      string    `json:"targetId"`
	AppID         string    `json:"appId"`
	EnvironmentID string    `json:"environmentId"`
	ProjectID     string    `json:"projectId"`
	Provider      string    `json:"provider"`
	TargetType    string    `json:"targetType"`
	ResourceID    string    `json:"resourceId"`
	ClusterID     string    `json:"clusterId,omitempty"`
	Namespace     string    `json:"namespace,omitempty"`
	IsDefault     bool      `json:"isDefault"`
	CreatedBy     string    `json:"createdBy"`
	Version       int64     `json:"version"`
	CreatedAt     time.Time `json:"createdAt"`
}

type CreateInfraTargetRequest struct {
	EnvironmentID string `json:"environmentId"`
	ResourceID    string `json:"resourceId"`
	TargetType    string `json:"targetType"`
	ClusterID     string `json:"clusterId,omitempty"`
	Namespace     string `json:"namespace,omitempty"`
	IsDefault     bool   `json:"isDefault,omitempty"`
}

// Nothing records these yet, so their endpoints say so instead of answering.
const (
	MsgVersionHistoryNotStored = "version history and input schemas are not stored yet"
	MsgRunOutputNotStored      = "run logs and events are not stored yet"
	MsgProjectStateNotStored   = "project resources and outputs are not stored yet"
)
