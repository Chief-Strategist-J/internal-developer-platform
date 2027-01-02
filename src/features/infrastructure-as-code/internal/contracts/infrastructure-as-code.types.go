/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE DOMAIN TYPES (V.3 role 04)

1. Purpose:
   - Domain models, DTOs, policy configuration snapshots, enumerations and typed errors for the multi-cloud IaC pipeline.
2. Invariants:
   - Pure value types: no IO, no clock reads, no environment access.
   - Every threshold, role name, region and catalog entry arrives through Policy (built from the centralized ConfigMap).
   - Zero inline comments below this header.
*/

package contracts

import (
	"errors"
	"time"
)

const (
	ModuleActive = "ACTIVE"

	EngineOpenTofu  = "opentofu"
	EngineTerraform = "terraform"

	InputBool = "bool"
	InputInt  = "int"

	SCMProviderGitHub = "github"
	SCMProviderGitLab = "gitlab"
	SCMServiceRef     = "infrastructure-as-code"

	CloudAWS = "aws"
	CloudGCP = "gcp"

	OpCreate  = "CREATE"
	OpUpdate  = "UPDATE"
	OpDestroy = "DESTROY"
	OpImport  = "IMPORT"

	StatusRequested        = "REQUESTED"
	StatusGenerating       = "GENERATING"
	StatusPlanning         = "PLANNING"
	StatusAwaitingApproval = "AWAITING_APPROVAL"
	StatusApproved         = "APPROVED"
	StatusApplying         = "APPLYING"
	StatusVerifying        = "VERIFYING"
	StatusSucceeded        = "SUCCEEDED"
	StatusPartial          = "PARTIAL"
	StatusFailed           = "FAILED"
	StatusBlocked          = "BLOCKED"
	StatusCancelled        = "CANCELLED"

	ClassNormal          = "NORMAL"
	ClassCost            = "COST"
	ClassIAM             = "IAM"
	ClassDataDestructive = "DATA_DESTRUCTIVE"

	FailAuth     = "AUTH"
	FailQuota    = "QUOTA"
	FailProvider = "PROVIDER"
	FailConfig   = "CONFIG"
	FailState    = "STATE_INTEGRITY"
	FailVerify   = "VERIFY"
	FailScan     = "STATIC_SCAN"
	FailExpired  = "APPROVAL_EXPIRED"

	RetainSnapshot  = "retain-snapshot"
	DeleteConfirmed = "delete-confirmed"

	StackActive = "ACTIVE"
	StackFrozen = "FROZEN"

	ResourceActive    = "ACTIVE"
	ResourceDestroyed = "DESTROYED"

	SavingsOpen     = "OPEN"
	SavingsAccepted = "ACCEPTED"

	DriftOpen     = "OPEN"
	DriftResolved = "RESOLVED"

	ResolveCodify = "codify"
	ResolveRevert = "revert"
	ResolveImport = "import"

	WriterPlatform = "platform"
	WriterService  = "cloud-service"
	WriterHuman    = "human"
	WriterUnknown  = "unknown"

	DriftDrifted   = "DRIFT"
	DriftUnmanaged = "UNMANAGED"

	ActionNoop    = "no-op"
	ActionCreate  = "create"
	ActionUpdate  = "update"
	ActionDelete  = "delete"
	ActionReplace = "replace"

	EventRunRequested  = "iac.run.requested.v1"
	EventRunTransition = "iac.run.transitioned.v1"
	EventPageSecurity  = "iac.alert.page-security.v1"
	EventPagePlatform  = "iac.alert.page-platform.v1"
	EventSettings      = "iac.settings.updated.v1"
	EventDrift         = "iac.drift.detected.v1"
	EventSavings       = "iac.savings.accepted.v1"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrConflict      = errors.New("state conflict")
	ErrVersion       = errors.New("version mismatch")
	ErrUnavailable   = errors.New("dependency unavailable")
	ErrNotConfigured = errors.New("dependency not configured")
)

type Principal struct {
	ID       string
	TenantID string
	Roles    []string
}

type InputSpec struct {
	Name     string
	Type     string
	Required bool
	Enum     []string
}

type SizeClass struct {
	Name   string
	Prices map[string]float64
}

type Module struct {
	Name         string      `json:"name"`
	Version      string      `json:"version"`
	Status       string      `json:"status"`
	StackKind    string      `json:"stackKind"`
	DataBearing  bool        `json:"dataBearing"`
	SpotTolerant bool        `json:"spotTolerant"`
	Clouds       []string    `json:"clouds"`
	AllowedTypes []string    `json:"allowedTypes"`
	Inputs       []InputSpec `json:"inputs"`
	SizeClasses  []SizeClass `json:"sizeClasses"`
	Engine       string      `json:"-"`
}

type Policy struct {
	Catalog          []Module
	EnvClasses       map[string]string
	Regions          map[string][]string
	Flows            []string
	TTLHours         map[string]int
	RequiredTags     []string
	EncryptedTypes   []string
	DataTypes        []string
	PrimitiveRoles   []string
	AdminPolicies    []string
	OpenCIDRs        []string
	ProtectedInputs  []string
	IAMTypes         []string
	WildcardTokens   []string
	CustomerKeyLabel string
	TenantOwnerRole  string
	BudgetRole       string
	DataOwnerRole    string
	SecurityRole     string
	SettingsRole     string
	NormalSelf       bool
	DataApprovers    int
	ChangeThreshold  float64
	DefaultBudget    float64
	WarnRatio        float64
	BlockExhausted   bool
	EgressPerGB      float64
	SpotClasses      []string
	PlanMaxAge       time.Duration
	ApprovalTimeout  time.Duration
	LockMaxAge       time.Duration
	DriftInterval    time.Duration
	DriftSLA         time.Duration
	DriftSecuritySLA time.Duration
	StateMaxDrop     int
	SessionMax       time.Duration
	PerCloudLimit    int
	RoleTemplate     string
	AccountTemplate  string
	AWSAudience      string
	Engine           string
	TerraformVersion string
	Backends         map[string]Backend
}

type PlannedResource struct {
	Address    string            `json:"address"`
	Type       string            `json:"type"`
	Actions    []string          `json:"actions"`
	Tags       map[string]string `json:"tags"`
	Region     string            `json:"region"`
	Scope      string            `json:"scope"`
	Public     bool              `json:"public"`
	CIDRs      []string          `json:"cidrs"`
	KeyLabel   string            `json:"keyLabel"`
	IAMActions []string          `json:"iamActions"`
	IAMTargets []string          `json:"iamTargets"`
	IAMRoles   []string          `json:"iamRoles"`
	Deletion   bool              `json:"deletionProtection"`
	Monthly    float64           `json:"monthlyUsd"`
	EgressGB   float64           `json:"egressGb"`
	MovedFrom  string            `json:"movedFrom,omitempty"`
}

type PlanDoc struct {
	Scope     string            `json:"scope"`
	Resources []PlannedResource `json:"resources"`
}

type PlanSummary struct {
	Hash    string  `json:"hash"`
	Add     int     `json:"add"`
	Change  int     `json:"change"`
	Destroy int     `json:"destroy"`
	Replace int     `json:"replace"`
	Doc     PlanDoc `json:"-"`
}

type Violation struct {
	Rule    string `json:"rule"`
	Address string `json:"address"`
	Detail  string `json:"detail"`
}

type PolicyResult struct {
	Pass            bool        `json:"pass"`
	Violations      []Violation `json:"violations"`
	DataDestructive bool        `json:"dataDestructive"`
	IAMChange       bool        `json:"iamChange"`
}

type CostResult struct {
	MonthlyDelta  float64  `json:"monthlyDelta"`
	Projected     float64  `json:"projected"`
	Budget        float64  `json:"budget"`
	Headroom      float64  `json:"headroom"`
	OverThreshold bool     `json:"overThreshold"`
	OverBudget    bool     `json:"overBudget"`
	EgressFlagged bool     `json:"egressFlagged"`
	EgressMonthly float64  `json:"egressMonthly"`
	Suggestions   []string `json:"suggestions"`
	Assumptions   []string `json:"assumptions"`
}

type Approval struct {
	ApproverID string    `json:"approverId"`
	Role       string    `json:"role"`
	PlanHash   string    `json:"planHash"`
	At         time.Time `json:"at"`
}

type Transition struct {
	From   string    `json:"from"`
	To     string    `json:"to"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

type Run struct {
	TraceContext      map[string]string `json:"-"`
	ID                string            `json:"-"`
	PublicID          string            `json:"id"`
	TenantID          string            `json:"tenantId"`
	RequesterID       string            `json:"requesterId"`
	Cloud             string            `json:"cloud"`
	Env               string            `json:"env"`
	EnvClass          string            `json:"envClass"`
	Module            string            `json:"module"`
	ModuleVersion     string            `json:"moduleVersion"`
	StackKind         string            `json:"stackKind"`
	StackKey          string            `json:"stackKey"`
	Operation         string            `json:"operation"`
	ResourceID        string            `json:"resourceId,omitempty"`
	Inputs            map[string]any    `json:"inputs"`
	Status            string            `json:"status"`
	PlanHash          string            `json:"planHash,omitempty"`
	Plan              PlanSummary       `json:"plan"`
	Policy            PolicyResult      `json:"policy"`
	Cost              CostResult        `json:"cost"`
	ChangeClass       string            `json:"changeClass"`
	RequiredApprovals []string          `json:"requiredApprovals"`
	Approvals         []Approval        `json:"approvals"`
	Retention         string            `json:"retentionDecision,omitempty"`
	FailureClass      string            `json:"failureClass,omitempty"`
	IdempotencyKey    string            `json:"-"`
	RequestHash       string            `json:"-"`
	Attempt           int               `json:"attempt"`
	Automated         bool              `json:"automated"`
	SourceRef         string            `json:"sourceRef,omitempty"`
	Transitions       []Transition      `json:"transitions"`
	PlannedAt         time.Time         `json:"plannedAt"`
	CreatedAt         time.Time         `json:"createdAt"`
	UpdatedAt         time.Time         `json:"updatedAt"`
	Version           int64             `json:"version"`
}

type Stack struct {
	TenantID      string    `json:"tenantId"`
	Key           string    `json:"key"`
	Cloud         string    `json:"cloud"`
	Status        string    `json:"status"`
	LockRunID     string    `json:"lockRunId,omitempty"`
	LockedAt      time.Time `json:"lockedAt"`
	StateHash     string    `json:"stateHash"`
	Lineage       string    `json:"lineage"`
	ResourceCount int       `json:"resourceCount"`
	Serial        int64     `json:"serial"`
	LastDriftAt   time.Time `json:"lastDriftAt"`
	Version       int64     `json:"version"`
}

type Resource struct {
	ID          string         `json:"-"`
	PublicID    string         `json:"id"`
	TenantID    string         `json:"tenantId"`
	StackKey    string         `json:"stackKey"`
	Cloud       string         `json:"cloud"`
	Env         string         `json:"env"`
	Module      string         `json:"module"`
	Version     string         `json:"moduleVersion"`
	Inputs      map[string]any `json:"inputs"`
	DataBearing bool           `json:"dataBearing"`
	Monthly     float64        `json:"monthlyUsd"`
	Status      string         `json:"status"`
	ExpiresAt   *time.Time     `json:"expiresAt,omitempty"`
	LastRunID   string         `json:"lastRunId"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
	Revision    int64          `json:"version"`
}

type Settings struct {
	TenantID        string    `json:"tenantId"`
	BudgetUSD       float64   `json:"budgetUsd"`
	ChangeThreshold float64   `json:"changeThresholdUsd"`
	UpdatedBy       string    `json:"updatedBy"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Version         int64     `json:"version"`
	Setup           []string  `json:"setup,omitempty"`
}

type Savings struct {
	ID         string         `json:"-"`
	PublicID   string         `json:"id"`
	TenantID   string         `json:"tenantId"`
	ResourceID string         `json:"resourceId"`
	Kind       string         `json:"kind"`
	Changes    map[string]any `json:"changes"`
	Monthly    float64        `json:"estimatedMonthlySaving"`
	Status     string         `json:"status"`
	RunID      string         `json:"runId,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
	Version    int64          `json:"version"`
}

type DriftFinding struct {
	ID              string    `json:"-"`
	PublicID        string    `json:"id"`
	TenantID        string    `json:"tenantId"`
	StackKey        string    `json:"stackKey"`
	Kind            string    `json:"kind"`
	Address         string    `json:"address"`
	Writer          string    `json:"writer"`
	WriterPrincipal string    `json:"writerPrincipal"`
	Security        bool      `json:"securityRelevant"`
	DataBearing     bool      `json:"dataBearing"`
	Treatment       string    `json:"treatment"`
	DueAt           time.Time `json:"dueAt"`
	Status          string    `json:"status"`
	Resolution      string    `json:"resolution,omitempty"`
	ResolvedBy      string    `json:"resolvedBy,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	Version         int64     `json:"version"`
}

type StateMeta struct {
	Hash          string
	Lineage       string
	Serial        int64
	ResourceCount int
	Valid         bool
}

type StateVerdict struct {
	Restore bool
	Page    bool
	Reason  string
}

type Backend struct {
	Type    string
	Bucket  string
	KeyRoot string
	KMSKey  string
	Lock    bool
}

type OutboxEvent struct {
	ID           string
	TenantID     string
	AggregateID  string
	EventType    string
	Payload      []byte
	OccurredAt   time.Time
	TraceContext map[string]string
}

type RunnerIdentity struct {
	Engine         string
	Role           string
	ServiceAccount string
	SessionName    string
	Audience       string
	SessionSeconds int
	Tags           map[string]string
}

type PlanRequest struct {
	Run      Run
	Identity RunnerIdentity
	Config   string
	DryRun   bool
	Key      string
}

type PlanResult struct {
	Summary  PlanSummary
	ErrClass string
}

type ApplyResult struct {
	Applied  bool   `json:"applied"`
	Partial  bool   `json:"partial"`
	ErrClass string `json:"errorClass"`
}

type DriftChange struct {
	Address         string `json:"address"`
	WriterKind      string `json:"writerKind"`
	WriterPrincipal string `json:"writerPrincipal"`
	Security        bool   `json:"security"`
	DataBearing     bool   `json:"dataBearing"`
}

type Unmanaged struct {
	Address      string `json:"address"`
	InOurAccount bool   `json:"inOurAccount"`
	OwnerKnown   bool   `json:"ownerKnown"`
}

type DriftScan struct {
	Changes   []DriftChange
	Unmanaged []Unmanaged
}

type RunFilter struct {
	Status string
	Limit  int
}

// PageAfter asks for the rows following ID; a zero Limit asks for all of them.
type PageAfter struct {
	ID    string
	Limit int
}

type ResourceFilter struct {
	Env   string
	Cloud string
}

type PlanPreview struct {
	Plan              PlanSummary  `json:"plan"`
	Policy            PolicyResult `json:"policy"`
	Cost              CostResult   `json:"cost"`
	ChangeClass       string       `json:"changeClass"`
	RequiredApprovals []string     `json:"requiredApprovals"`
}

type PriceRow struct {
	SizeClass  string  `json:"sizeClass"`
	Cloud      string  `json:"cloud"`
	MonthlyUSD float64 `json:"monthlyUsd"`
}

type CostSummary struct {
	TenantID  string             `json:"tenantId"`
	Budget    float64            `json:"budgetUsd"`
	Estimated float64            `json:"estimatedMonthlyUsd"`
	Headroom  float64            `json:"headroomUsd"`
	WarnAt    float64            `json:"warnAtUsd"`
	Warning   bool               `json:"warning"`
	PerCloud  map[string]float64 `json:"perCloud"`
	Actual    *float64           `json:"actualMonthlyUsd"`
}

type SCMTarget struct {
	Provider   string
	BaseURL    string
	Repository string
	Branch     string
	Token      string
}
