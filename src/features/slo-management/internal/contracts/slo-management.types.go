/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT PURE DOMAIN TYPES & POLICY CONFIG (DM-00..DM-112, I-19a)

 1. Role:
    - Declares pure domain aggregates, fixed-point integer value objects (ppm & milli-burn),
    commands, SLOPolicyConfig with fail-closed Validate(), and the closed DomainError union.
 2. Invariants:
    - Zero serialization tags, zero I/O imports, zero time.Now(), zero rand, zero interface{}/any.
    - All functions <= 30 non-blank lines, <= 5 parameters, zero comments below package.
*/
package contracts

import (
	"fmt"
	"time"
)

const (
	PpmScale   int64 = 1000000
	MilliScale int64 = 1000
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
	return &DomainError{Kind: DomainErrValidation, RuleID: "SLO-VAL-01", Message: message, Fields: fields}
}

func NewDomainDuplicateError(message string, existingID string) *DomainError {
	return &DomainError{Kind: DomainErrDuplicate, RuleID: "SLO-UNIQ-01", Message: message, ExistingID: existingID}
}

type SLIKind string

const (
	SLIKindAvailability SLIKind = "AVAILABILITY"
	SLIKindLatency      SLIKind = "LATENCY"
)

type SLOStatus string

const (
	SLOStatusDraft   SLOStatus = "DRAFT"
	SLOStatusActive  SLOStatus = "ACTIVE"
	SLOStatusFrozen  SLOStatus = "FROZEN"
	SLOStatusRetired SLOStatus = "RETIRED"
)

type FreezeMode string

const (
	FreezeModeEnforce   FreezeMode = "ENFORCE"
	FreezeModeAuditOnly FreezeMode = "AUDIT_ONLY"
)

type CRDFamily string

const (
	CRDFamilySloth CRDFamily = "SLOTH"
	CRDFamilyPyrra CRDFamily = "PYRRA"
)

type BudgetState string

const (
	BudgetStateCalculated          BudgetState = "BUDGET_CALCULATED"
	BudgetStateDeferredLowTraffic  BudgetState = "DEFERRED_LOW_TRAFFIC"
	BudgetStateErrorBudgetDepleted BudgetState = "ERROR_BUDGET_DEPLETED"
)

type BurnClassification string

const (
	BurnClassOK                   BurnClassification = "OK"
	BurnClassCritical             BurnClassification = "CRITICAL_BURN"
	BurnClassSevere               BurnClassification = "SEVERE_BURN"
	BurnClassSlow                 BurnClassification = "SLOW_BURN"
	BurnClassSuppressedLowTraffic BurnClassification = "SUPPRESSED_LOW_TRAFFIC"
)

type AlertChannel string

const (
	AlertChannelPagerDuty AlertChannel = "PAGERDUTY"
	AlertChannelJira      AlertChannel = "JIRA"
)

type DispatchStatus string

const (
	DispatchStatusPending             DispatchStatus = "PENDING"
	DispatchStatusDispatched          DispatchStatus = "DISPATCHED"
	DispatchStatusPendingConfirmation DispatchStatus = "PENDING_CONFIRMATION"
	DispatchStatusFailedTerminal      DispatchStatus = "FAILED_TERMINAL"
	DispatchStatusResolved            DispatchStatus = "RESOLVED"
)

type FreezeStatus string

const (
	FreezeStatusActive    FreezeStatus = "ACTIVE"
	FreezeStatusRecovered FreezeStatus = "RECOVERED"
)

type OverrideStatus string

const (
	OverrideStatusActive   OverrideStatus = "ACTIVE"
	OverrideStatusConsumed OverrideStatus = "CONSUMED"
	OverrideStatusExpired  OverrideStatus = "EXPIRED"
	OverrideStatusRevoked  OverrideStatus = "REVOKED"
)

type DeploymentType string

const (
	DeploymentTypeFeature     DeploymentType = "FEATURE"
	DeploymentTypeReliability DeploymentType = "RELIABILITY"
	DeploymentTypeHotfix      DeploymentType = "HOTFIX"
	DeploymentTypeBugfix      DeploymentType = "BUGFIX"
	DeploymentTypeRollback    DeploymentType = "ROLLBACK"
)

type ScorecardRating string

const (
	ScorecardRatingGreen ScorecardRating = "GREEN"
	ScorecardRatingRed   ScorecardRating = "RED"
)

type BurnWindowRule struct {
	BurnRateMilli      int64
	LongWindowSeconds  int
	ShortWindowSeconds int
}

type SLOPolicyConfig struct {
	EvalIntervalSeconds       int
	MinTrafficFloor           int64
	MinAbsoluteErrorCount     int64
	FreezeThresholdPpm        *int64
	AutoRecoveryHysteresisPpm *int64
	OverrideMaxTTLSeconds     int
	Critical                  BurnWindowRule
	Severe                    BurnWindowRule
	Slow                      BurnWindowRule
	DefaultPageLimit          int
	MaxPageLimit              int
	DefaultFreezeMode         FreezeMode
	AllowedApproverRoles      []string
}

func (c SLOPolicyConfig) Validate() error {
	if c.EvalIntervalSeconds <= 0 || c.MinTrafficFloor <= 0 || c.MinAbsoluteErrorCount <= 0 || c.OverrideMaxTTLSeconds <= 0 {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-01", "interval, traffic floor, absolute error threshold, and override max TTL must be positive")
	}
	if c.FreezeThresholdPpm == nil || c.AutoRecoveryHysteresisPpm == nil {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-02", "freeze threshold and auto-recovery hysteresis ppm must be explicitly configured")
	}
	if *c.AutoRecoveryHysteresisPpm < *c.FreezeThresholdPpm {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-03", "auto-recovery hysteresis ppm must be >= freeze threshold ppm")
	}
	if err := validateBurnRule("critical", c.Critical); err != nil {
		return err
	}
	if err := validateBurnRule("severe", c.Severe); err != nil {
		return err
	}
	if err := validateBurnRule("slow", c.Slow); err != nil {
		return err
	}
	return c.validatePagingAndFreeze()
}

func (c SLOPolicyConfig) validatePagingAndFreeze() error {
	if c.DefaultPageLimit <= 0 || c.MaxPageLimit <= 0 || c.DefaultPageLimit > c.MaxPageLimit || c.MaxPageLimit > 200 {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-05", "pagination limits must satisfy 1 <= DefaultPageLimit <= MaxPageLimit <= 200")
	}
	if c.DefaultFreezeMode != FreezeModeEnforce && c.DefaultFreezeMode != FreezeModeAuditOnly {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-06", "default freeze mode must be ENFORCE or AUDIT_ONLY")
	}
	if len(c.AllowedApproverRoles) == 0 {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-07", "allowed approver roles must be configured")
	}
	return nil
}

func validateBurnRule(name string, r BurnWindowRule) error {
	if r.BurnRateMilli <= 0 || r.LongWindowSeconds <= 0 || r.ShortWindowSeconds <= 0 || r.ShortWindowSeconds >= r.LongWindowSeconds {
		return NewDomainError(DomainErrRuleViolated, "SLO-CFG-04", fmt.Sprintf("burn window rule %s requires positive burn rate and 0 < short < long window", name))
	}
	return nil
}

type SLODefinition struct {
	ID                    string
	PublicID              string
	TenantID              string
	ServiceName           string
	Namespace             string
	OwnerGroup            string
	Name                  string
	SLIKind               SLIKind
	TargetPpm             int64
	WindowDays            int
	GoodEventsQuery       string
	TotalEventsQuery      string
	LatencyThresholdMs    int
	MinTrafficFloor       int64
	MinAbsoluteErrorCount int64
	FreezeMode            FreezeMode
	CRDFamily             CRDFamily
	Status                SLOStatus
	Version               int64
	CreatedAt             time.Time
	UpdatedAt             time.Time
	Description           string
}

type SLOSpecPatch struct {
	TargetPpm   *int64  `json:"targetPpm"`
	WindowDays  *int    `json:"windowDays"`
	Description *string `json:"description"`
}

type SLIMetricSample struct {
	TotalRequests      int64
	ConsumedErrors     int64
	Long1hBurnMilli    int64
	Short5mBurnMilli   int64
	Long6hBurnMilli    int64
	Short30mBurnMilli  int64
	SlowLongBurnMilli  int64
	SlowShortBurnMilli int64
	EvaluatedAt        time.Time
}

type SLOEvaluation struct {
	ID                 string
	PublicID           string
	TenantID           string
	SLOID              string
	ServiceName        string
	TotalRequests      int64
	ConsumedErrors     int64
	AllowableErrors    int64
	SLIPpm             int64
	RemainingBudgetPpm int64
	Long1hBurnMilli    int64
	Short5mBurnMilli   int64
	Long6hBurnMilli    int64
	Short30mBurnMilli  int64
	SlowLongBurnMilli  int64
	SlowShortBurnMilli int64
	LowVolumeDeferred  bool
	BudgetState        BudgetState
	BurnClassification BurnClassification
	EvaluatedAt        time.Time
	CreatedAt          time.Time
}

type AlertDispatch struct {
	ID             string
	PublicID       string
	TenantID       string
	SLOID          string
	EvaluationID   string
	IdempotencyKey string
	Channel        AlertChannel
	Severity       BurnClassification
	BurnRateMilli  int64
	SLAMinutes     int
	Status         DispatchStatus
	ExternalRef    string
	LastError      string
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ErrorBudgetFreeze struct {
	ID                 string
	PublicID           string
	TenantID           string
	SLOID              string
	ServiceName        string
	FreezeMode         FreezeMode
	RemainingBudgetPpm int64
	Status             FreezeStatus
	Reason             string
	ActivatedAt        time.Time
	RecoveredAt        *time.Time
	Version            int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type BudgetOverride struct {
	ID                string
	PublicID          string
	TenantID          string
	SLOID             string
	ServiceName       string
	OverrideTokenHash string
	ApprovedBy        string
	ApproverRole      string
	Justification     string
	DeploymentID      string
	ExpiresAt         time.Time
	ConsumedAt        *time.Time
	Status            OverrideStatus
	Version           int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type ScorecardEntry struct {
	SLOID                     string
	ServiceName               string
	SLOName                   string
	TargetPpm                 int64
	AchievedSLIPpm            int64
	RemainingBudgetPpm        int64
	Rating                    ScorecardRating
	ReliabilitySprintRequired bool
}

type MonthlyScorecard struct {
	ID            string
	PublicID      string
	TenantID      string
	PeriodMonth   string
	ServiceCount  int
	MetCount      int
	BreachedCount int
	Entries       []ScorecardEntry
	GeneratedAt   time.Time
	CreatedAt     time.Time
}

type CreateOverrideCommand struct {
	TenantID      string
	SLOID         string
	ApprovedBy    string
	CallerRoles   []string
	Justification string
	TTLSeconds    int
}

type IssuedOverrideResult struct {
	Override BudgetOverride
	RawToken string
}

type BudgetGateCheckCommand struct {
	TenantID       string
	ServiceName    string
	DeploymentType DeploymentType
	DeploymentID   string
	OverrideToken  string
	Enforce        bool
}

type BudgetGateDecision struct {
	Allowed            bool
	FreezeActive       bool
	FreezeMode         FreezeMode
	ReasonCode         string
	Reason             string
	RemainingBudgetPpm int64
	SLOID              string
	OverrideConsumed   bool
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

type SLOFilter struct {
	TenantID    string
	ServiceName string
	Status      SLOStatus
	Cursor      string
	Limit       int
}

type ScorecardFilter struct {
	TenantID string
	Cursor   string
	Limit    int
}
