/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE TEMPLATES PURE DOMAIN TYPES & ERRORS (DM-00..DM-112)

 1. Role:
    - Declares all pure domain aggregates, value objects, commands, policy config, and the closed DomainError union.
    - Enforces zero serialization tags, zero I/O imports, zero time.Now(), zero rand, and zero untyped containers.
 2. Invariants:
    - Every DomainErrorKind maps exhaustively in contracts/service-templates.schema.go.
    - PolicyConfig fails closed when required bounds or allowlists are unset.
    - Zero comments below the package declaration.
*/
package contracts

import (
	"fmt"
	"strings"
	"time"
)

type DomainErrorKind string

const (
	DomainErrValidation            DomainErrorKind = "VALIDATION_FAILED"
	DomainErrForbidden             DomainErrorKind = "FORBIDDEN"
	DomainErrNotFound              DomainErrorKind = "NOT_FOUND"
	DomainErrConflict              DomainErrorKind = "STATE_CONFLICT"
	DomainErrDuplicate             DomainErrorKind = "DUPLICATE_RESOURCE"
	DomainErrPreconditionFailed    DomainErrorKind = "PRECONDITION_FAILED"
	DomainErrRuleViolated          DomainErrorKind = "RULE_VIOLATED"
	DomainErrPlanLimitReached      DomainErrorKind = "PLAN_LIMIT_REACHED"
	DomainErrDependencyUnavailable DomainErrorKind = "DEPENDENCY_UNAVAILABLE"
	DomainErrInternal              DomainErrorKind = "INTERNAL_ERROR"
)

type DomainFieldViolation struct {
	Pointer string
	Detail  string
	RuleID  string
}

type DomainError struct {
	Kind       DomainErrorKind
	RuleID     string
	Message    string
	ExistingID string
	Fields     []DomainFieldViolation
	Cause      error
}

func (e *DomainError) Error() string {
	if e.RuleID != "" {
		return fmt.Sprintf("[%s] %s", e.RuleID, e.Message)
	}
	return e.Message
}

func (e *DomainError) Unwrap() error {
	return e.Cause
}

func NewDomainError(kind DomainErrorKind, ruleID string, message string) *DomainError {
	return &DomainError{Kind: kind, RuleID: ruleID, Message: message}
}

func NewDomainFieldError(message string, fields []DomainFieldViolation) *DomainError {
	return &DomainError{Kind: DomainErrValidation, RuleID: "ST-PARAM-01", Message: message, Fields: fields}
}

func NewDomainDuplicateError(message string, existingID string) *DomainError {
	return &DomainError{Kind: DomainErrDuplicate, RuleID: "ST-UNIQ-01", Message: message, ExistingID: existingID}
}

type TemplateVersionStatus string

const (
	TemplateStatusDraft      TemplateVersionStatus = "DRAFT"
	TemplateStatusActive     TemplateVersionStatus = "ACTIVE"
	TemplateStatusDeprecated TemplateVersionStatus = "DEPRECATED"
	TemplateStatusYanked     TemplateVersionStatus = "YANKED"
)

type TemplateVariant string

const (
	VariantStateless TemplateVariant = "STATELESS"
	VariantWorker    TemplateVariant = "WORKER"
	VariantBatch     TemplateVariant = "BATCH"
	VariantStateful  TemplateVariant = "STATEFUL"
)

type ScaffoldRequestStatus string

const (
	ScaffoldStatusPending           ScaffoldRequestStatus = "PENDING"
	ScaffoldStatusValidated         ScaffoldRequestStatus = "VALIDATED"
	ScaffoldStatusRendered          ScaffoldRequestStatus = "RENDERED"
	ScaffoldStatusVerified          ScaffoldRequestStatus = "VERIFIED"
	ScaffoldStatusRepoCreated       ScaffoldRequestStatus = "REPO_CREATED"
	ScaffoldStatusWorkloadSubmitted ScaffoldRequestStatus = "WORKLOAD_SUBMITTED"
	ScaffoldStatusScaffolded        ScaffoldRequestStatus = "SCAFFOLDED"
	ScaffoldStatusFirstDeployReady  ScaffoldRequestStatus = "FIRST_DEPLOY_READY"
	ScaffoldStatusPendingArchive    ScaffoldRequestStatus = "PENDING_ARCHIVE"
	ScaffoldStatusAborted           ScaffoldRequestStatus = "ABORTED"
)

type UpgradeClass string

const (
	UpgradeClassRoutine      UpgradeClass = "ROUTINE"
	UpgradeClassSecurity     UpgradeClass = "SECURITY"
	UpgradeClassPolicyDriven UpgradeClass = "POLICY_DRIVEN"
)

type UpgradePRStatus string

const (
	UpgradeStatusPending               UpgradePRStatus = "PENDING"
	UpgradeStatusPROpen                UpgradePRStatus = "PR_OPEN"
	UpgradeStatusNeedsManualResolution UpgradePRStatus = "NEEDS_MANUAL_RESOLUTION"
	UpgradeStatusChecksPassed          UpgradePRStatus = "CHECKS_PASSED"
	UpgradeStatusChecksBlocked         UpgradePRStatus = "CHECKS_BLOCKED"
	UpgradeStatusMerged                UpgradePRStatus = "MERGED"
	UpgradeStatusOffPath               UpgradePRStatus = "OFF_PATH"
)

type ParameterType string

const (
	ParamTypeString ParameterType = "STRING"
	ParamTypeInt    ParameterType = "INT"
	ParamTypeBool   ParameterType = "BOOL"
	ParamTypeEnum   ParameterType = "ENUM"
)

type SecretMechanism string

const (
	SecretMechanismSealedSecrets  SecretMechanism = "SEALED_SECRETS"
	SecretMechanismExternalSecret SecretMechanism = "EXTERNAL_SECRETS_OPERATOR"
	SecretMechanismCSI            SecretMechanism = "SECRETS_STORE_CSI_DRIVER"
)

type ParameterSpec struct {
	Key            string
	Type           ParameterType
	Required       bool
	AllowlistRegex string
	EnumValues     []string
	MaxLength      int
}

type TemplateAnswer struct {
	Key   string
	Value string
}

type TemplateFixture struct {
	Variant TemplateVariant
	Answers []TemplateAnswer
}

type RenderedFile struct {
	Path      string
	Content   string
	IsSymlink bool
	LinkDest  string
}

type GoldenPathEvidence struct {
	RunAsNonRoot           bool
	AllowPrivEscalation    bool
	CapabilitiesDroppedAll bool
	SeccompRuntimeDefault  bool
	ReadOnlyRootFS         bool
	ExplicitWritableMounts []string
	BaseImagePinnedDigest  bool
	ImagePullPolicy        string
	CIPipelineStages       []string
	HasCanaryRollout       bool
	HasAnalysisTemplate    bool
	HasResourceRequests    bool
	HasResourceLimits      bool
	HasGovernanceLabels    bool
	HasAutoscaler          bool
	StaticReplicasPresent  bool
	HasPDB                 bool
	PDBUnhealthyPolicy     string
	HasNetworkPolicyAllow  bool
	HasEnvoyOrWasmFilter   bool
	HasHealthProbes        bool
	HasStatefulRetention   bool
	HasBackupPlanSelector  bool
	SecretRefsOnly         bool
	SecretMechanism        SecretMechanism
	HasSubPathSecretMount  bool
	HasTelemetryWired      bool
	HasSLOsAndAlerts       bool
	HasRunbookLink         bool
	HasOwnershipMetadata   bool
	HasBranchProtection    bool
	HasCodeownersLineage   bool
}

type ServiceTemplatesPolicyConfig struct {
	RoutineUpgradeSLADays       int
	SecurityUpgradeSLADays      int
	MaxServiceNameLength        int
	MaxParametersCount          int
	MaxRenderedFiles            int
	MaxRenderedTotalBytes       int
	MaxConflictStreakForOffPath int
	DefaultGeneratorVersion     string
	RequiredPolicySHA           string
	AllowedSigningKeyIDs        []string
	AllowedUnsafeFeatures       []string
	AllowedRuntimes             []string
	DefaultPageLimit            int
	MaxPageLimit                int
	DefaultTier                 string
	DefaultReplicas             int
	DefaultCPURequest           string
	DefaultCPULimit             string
	DefaultMemoryRequest        string
	DefaultMemoryLimit          string
}

type policyCheck struct {
	ok                  bool
	field, rule, detail string
}

func (c ServiceTemplatesPolicyConfig) Validate() error {
	var bad []DomainFieldViolation
	rule := ""
	for _, check := range append(c.limitChecks(), c.workloadChecks()...) {
		if check.ok {
			continue
		}
		if rule == "" {
			rule = check.rule
		}
		bad = append(bad, DomainFieldViolation{Pointer: "/" + check.field, Detail: check.detail, RuleID: check.rule})
	}
	if len(bad) == 0 {
		return nil
	}
	return &DomainError{Kind: DomainErrRuleViolated, RuleID: rule, Message: policyMessage(bad), Fields: bad}
}

func policyMessage(bad []DomainFieldViolation) string {
	names := make([]string, 0, len(bad))
	for _, b := range bad {
		names = append(names, strings.TrimPrefix(b.Pointer, "/"))
	}
	return MsgPolicyInvalid + ": " + strings.Join(names, ", ")
}

func positive(value int, field, rule string) policyCheck {
	return policyCheck{value > 0, field, rule, "must be above zero"}
}

func filled(value, field, rule string) policyCheck {
	return policyCheck{strings.TrimSpace(value) != "", field, rule, "is required"}
}

func (c ServiceTemplatesPolicyConfig) limitChecks() []policyCheck {
	return []policyCheck{
		positive(c.RoutineUpgradeSLADays, "routineUpgradeSlaDays", "ST-CFG-01"),
		positive(c.SecurityUpgradeSLADays, "securityUpgradeSlaDays", "ST-CFG-01"),
		{c.MaxServiceNameLength > 0 && c.MaxServiceNameLength <= 63, "maxServiceNameLength", "ST-CFG-02", "must be between 1 and 63"},
		positive(c.MaxParametersCount, "maxParametersCount", "ST-CFG-03"),
		positive(c.MaxRenderedFiles, "maxRenderedFiles", "ST-CFG-03"),
		positive(c.MaxRenderedTotalBytes, "maxRenderedTotalBytes", "ST-CFG-03"),
		positive(c.MaxConflictStreakForOffPath, "maxConflictStreakForOffPath", "ST-CFG-04"),
		filled(c.DefaultGeneratorVersion, "defaultGeneratorVersion", "ST-CFG-04"),
		filled(c.RequiredPolicySHA, "requiredPolicySha", "ST-CFG-04"),
		{len(c.AllowedSigningKeyIDs) > 0, "allowedSigningKeyIds", "ST-CFG-05", "needs at least one entry"},
		{len(c.AllowedRuntimes) > 0, "allowedRuntimes", "ST-CFG-05", "needs at least one entry"},
	}
}

func (c ServiceTemplatesPolicyConfig) workloadChecks() []policyCheck {
	return []policyCheck{
		filled(c.DefaultTier, "defaultTier", "ST-CFG-06"),
		positive(c.DefaultReplicas, "defaultReplicas", "ST-CFG-06"),
		filled(c.DefaultCPURequest, "defaultCpuRequest", "ST-CFG-07"),
		filled(c.DefaultCPULimit, "defaultCpuLimit", "ST-CFG-07"),
		filled(c.DefaultMemoryRequest, "defaultMemoryRequest", "ST-CFG-07"),
		filled(c.DefaultMemoryLimit, "defaultMemoryLimit", "ST-CFG-07"),
	}
}

type TemplateVersion struct {
	ID                 string
	PublicID           string
	TenantID           string
	TemplateID         string
	Name               string
	Runtime            string
	Variant            TemplateVariant
	SemVer             string
	CommitSHA          string
	TagSignature       string
	SignedByKeyID      string
	ReviewedByPlatform bool
	ReviewedBySecurity bool
	OwnerGroup         string
	AllowedGroups      []string
	RepoURL            string
	OwnedPaths         []string
	RequestedUnsafe    []string
	TemplateFiles      []RenderedFile
	ParameterSchema    []ParameterSpec
	Fixtures           []TemplateFixture
	PolicySHA          string
	Status             TemplateVersionStatus
	SecretScanClean    bool
	SandboxBuildPassed bool
	GoldenPathEvidence GoldenPathEvidence
	PeerTemplatePaths  []string
	Version            int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type InstantiateCommand struct {
	TenantID         string
	IdempotencyKey   string
	TemplateID       string
	TemplateVerID    string
	ServiceName      string
	Namespace        string
	OwnerGroup       string
	RequestedBy      string
	CallerGroups     []string
	CostCenter       string
	Environment      string
	ImageRef         string
	IncidentTier     string
	OnCallPager      string
	RunbookURL       string
	Answers          []TemplateAnswer
	ExistingServices []string
	BotSigningKeyID  string
}

type ScaffoldRequest struct {
	ID                string
	PublicID          string
	TenantID          string
	IdempotencyKey    string
	TemplateVersionID string
	TemplateID        string
	TemplateSemVer    string
	TemplateSHA       string
	ServiceName       string
	Namespace         string
	OwnerGroup        string
	RequestedBy       string
	CostCenter        string
	RepoURL           string
	InitialCommitSHA  string
	WorkloadRequestID string
	Status            ScaffoldRequestStatus
	FailureReason     string
	Answers           []TemplateAnswer
	Version           int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type ServiceLineage struct {
	ID                string
	PublicID          string
	TenantID          string
	ServiceName       string
	Namespace         string
	OwnerGroup        string
	TemplateID        string
	TemplateVersionID string
	TemplateVersion   string
	TemplateCommitSHA string
	GeneratorVersion  string
	ParametersDigest  string
	RepoURL           string
	BaseBranch        string
	OffPath           bool
	ConflictStreak    int
	Answers           []TemplateAnswer
	ScaffoldedAt      time.Time
	Version           int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type LineageManifest struct {
	SchemaVersion     string
	TemplateID        string
	TemplateVersion   string
	TemplateCommitSHA string
	ScaffoldedAt      time.Time
	GeneratorVersion  string
	ParametersDigest  string
}

type WorkloadHandoffSpec struct {
	ID             string
	TenantID       string
	ServiceID      string
	Namespace      string
	WorkloadName   string
	Image          string
	Replicas       int
	CPURequest     string
	CPULimit       string
	MemoryRequest  string
	MemoryLimit    string
	IdempotencyKey string
	CostCenter     string
	Owner          string
	Environment    string
	IncidentTier   string
	OnCallPager    string
	RunbookURL     string
	TemplateID     string
	TemplateVer    string
	TemplateSHA    string
}

type UpgradeBatchCommand struct {
	TenantID          string
	TargetTemplateID  string
	Class             UpgradeClass
	CVEID             string
	PolicyPromoted    bool
	TemplateFixedPre  bool
	RequestedBy       string
	AllowPolicyBypass bool
}

type UpgradePR struct {
	ID            string
	PublicID      string
	TenantID      string
	LineageID     string
	ServiceName   string
	FromVersion   string
	ToVersion     string
	Class         UpgradeClass
	SLADeadline   time.Time
	PRURL         string
	BranchName    string
	HasConflicts  bool
	ConflictFiles []string
	CIPassed      bool
	PolicyPassed  bool
	Status        UpgradePRStatus
	Version       int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type OutboxEvent struct {
	ID               string
	TenantID         string
	AggregateType    string
	AggregateID      string
	AggregateVersion int64
	EventType        string
	SchemaVersion    string
	PayloadJSON      string
	OccurredAt       time.Time
}

type TemplateFilter struct {
	TenantID string
	Status   TemplateVersionStatus
	Cursor   string
	Limit    int
}

type LineageFilter struct {
	TenantID   string
	TemplateID string
	Cursor     string
	Limit      int
}
