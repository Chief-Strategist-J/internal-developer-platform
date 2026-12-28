/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK DOMAIN TYPES & GLOSSARY (V.3 role 04, DM-07)

1. Glossary (DM-07 — one term, one meaning):
   - RollbackEvent: Immutable-identity ledger record of a Tier 3 canary abort or Tier 5 post-promotion rollback.
   - ServiceFreeze: Per-tenant, per-service SHA freeze and repeat-rollback circuit breaker state (RB-05, RB-06).
   - SignalVerdict: Supervision evaluation outcome (SUCCESSFUL, FAILED, ERROR, INCONCLUSIVE).
   - RollbackPolicyConfig: Registry/config-derived thresholds (cfg.rb.*) with zero hardcoded magic values.
2. Invariants:
   - Domain errors form a closed set mapped to ProblemDetails codes.
   - Zero inline comments below this header.
*/

package contracts

import (
	"strings"
	"time"

	sharederrors "internal-developer-platform/src/shared/errors"
)

type RollbackMode string

const (
	RollbackModeCanaryAbort   RollbackMode = "CANARY_ABORT"
	RollbackModePostPromotion RollbackMode = "POST_PROMOTION"
)

type RollbackStatus string

const (
	RollbackStatusDetected           RollbackStatus = "DETECTED"
	RollbackStatusPausedInconclusive RollbackStatus = "PAUSED_INCONCLUSIVE"
	RollbackStatusAborting           RollbackStatus = "ABORTING"
	RollbackStatusAborted            RollbackStatus = "ABORTED"
	RollbackStatusRevertPROpened     RollbackStatus = "REVERT_PR_OPENED"
	RollbackStatusRolledBack         RollbackStatus = "ROLLED_BACK"
	RollbackStatusFailed             RollbackStatus = "FAILED"
)

type SignalVerdict string

const (
	VerdictSuccessful   SignalVerdict = "SUCCESSFUL"
	VerdictFailed       SignalVerdict = "FAILED"
	VerdictError        SignalVerdict = "ERROR"
	VerdictInconclusive SignalVerdict = "INCONCLUSIVE"
)

type BreakerState string

const (
	BreakerClosed BreakerState = "CLOSED"
	BreakerOpen   BreakerState = "OPEN"
)

type LedgerEvent string

const (
	LedgerEventInitiated      LedgerEvent = "automated_rollback.initiated"
	LedgerEventAborted        LedgerEvent = "automated_rollback.aborted"
	LedgerEventRevertPROpened LedgerEvent = "automated_rollback.revert_pr_opened"
	LedgerEventFailed         LedgerEvent = "automated_rollback.failed"
	LedgerEventGitReconciled  LedgerEvent = "automated_rollback.git_reconciled"
	LedgerEventBreakerReset   LedgerEvent = "automated_rollback.breaker_reset"
	LedgerEventGitSyncPage    LedgerEvent = "automated_rollback.git_sync_page"
)

type RuleID string

const (
	RuleIDRB01  RuleID = "RB-01"
	RuleIDRB02  RuleID = "RB-02"
	RuleIDRB03  RuleID = "RB-03"
	RuleIDRB04  RuleID = "RB-04"
	RuleIDRB05  RuleID = "RB-05"
	RuleIDRB06  RuleID = "RB-06"
	RuleIDRB07  RuleID = "RB-07"
	RuleIDRB08  RuleID = "RB-08"
	RuleIDRB09  RuleID = "RB-09"
	RuleIDRB10  RuleID = "RB-10"
	RuleIDRB11  RuleID = "RB-11"
	RuleIDRB12  RuleID = "RB-12"
	RuleIDEC11  RuleID = "EC-R11"
	RuleIDEC12  RuleID = "EC-R12"
	RuleIDEC02  RuleID = "EC-R02"
	RuleIDEC04  RuleID = "EC-R04"
	RuleIDFlags RuleID = "D-RB-FLAGS"
)

type SignalID string

const (
	SignalS1 SignalID = "S1"
	SignalS2 SignalID = "S2"
	SignalS3 SignalID = "S3"
	SignalS4 SignalID = "S4"
	SignalS5 SignalID = "S5"
)

type PreflightPath string

const (
	PathCanaryEligible   PreflightPath = "CANARY_ELIGIBLE"
	PathManualFixForward PreflightPath = "MANUAL_FIX_FORWARD"
	PathBlocked          PreflightPath = "BLOCKED"
	PathFreezeGateClear  PreflightPath = "FREEZE_GATE_CLEAR"
)

type StepName string

const (
	StepSetCanaryWeightZero  StepName = "set_canary_weight_zero"
	StepVerifyCanaryRPSZero  StepName = "verify_canary_rps_zero"
	StepVerifyStableCapacity StepName = "verify_stable_capacity"
	StepCaptureForensics     StepName = "capture_forensics"
	StepDeleteForensicPod    StepName = "delete_forensic_pod"
	StepDisableFeatureFlags  StepName = "disable_feature_flags"
	StepIsolateQuarantinePod StepName = "isolate_quarantined_pod"
	StepScaleDownCanary      StepName = "scale_down_canary"
	StepOpenSignedRevertPR   StepName = "open_signed_revert_pr"
	StepFreezeServiceSHA     StepName = "freeze_service_sha"
	StepVerifyArgoCDConverge StepName = "verify_argocd_convergence"
)

type PageOutcome string

const (
	PageOutcomeNone   PageOutcome = ""
	PageOutcomeOnCall PageOutcome = "PAGE_ON_CALL"
)

type RollbackPolicyConfig struct {
	ErrDelta          float64
	LatRatio          float64
	MinSample         int
	ConsecutiveErrMax int
	DrainDuration     time.Duration
	QuarantineTTL     time.Duration
	GitSyncWindow     time.Duration
	BreakerWindow     time.Duration
	MaxPerWindow      int
	RollbackWindow    int
	InconclusiveMax   time.Duration
	PeerErrThreshold  float64
	PeerMinDegraded   int
	SaturationMax     float64
	ScaleDownDelay    time.Duration
	SLOTarget         float64
	SLOShortWindow    time.Duration
	SLOLongWindow     time.Duration
	SLOFastBurn       float64
	SLOSlowBurn       float64
	SLOSegments       []string
	Soak              time.Duration
	ProbeThreshold    float64
	FirstDeployRole   string
	FirstDeployWait   time.Duration
	CorrelationWindow time.Duration
	CorrelationMin    int
}

func (p RollbackPolicyConfig) ValidateSLO() error {
	if p.SLOTarget > 0 && p.SLOTarget < 1 && p.SLOFastBurn > 0 && p.SLOSlowBurn > 0 && p.SLOShortWindow > 0 && p.SLOLongWindow > p.SLOShortWindow && len(p.SLOSegments) > 0 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: slo target, burn rates, windows (short < long), segments")
}

func (p RollbackPolicyConfig) ValidateFirstDeploy() error {
	if strings.TrimSpace(p.FirstDeployRole) != "" && p.FirstDeployWait > 0 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: first_deploy approver_role, approval_timeout_seconds")
}

func (p RollbackPolicyConfig) ValidateCorrelation() error {
	if p.CorrelationWindow > 0 && p.CorrelationMin > 1 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: correlation window_seconds, min_services (> 1)")
}

type SegmentSLO struct {
	Segment         string  `json:"segment"`
	ShortErrorRatio float64 `json:"shortErrorRatio"`
	LongErrorRatio  float64 `json:"longErrorRatio"`
	Observed        bool    `json:"observed"`
	Errored         bool    `json:"errored"`
}

type ProbeResult struct {
	Total     int
	Succeeded int
}

type Notification struct {
	TenantID       string
	ServiceName    string
	PublicID       string
	Summary        string
	RuleID         RuleID
	RevertPRURL    string
	ForensicBundle string
}

const (
	NotifyProviderPagerDuty = "pagerduty"
	NotifyProviderWebhook   = "webhook"
)

const LedgerEventPlatformIncident LedgerEvent = "automated_rollback.platform_incident"

func (p RollbackPolicyConfig) ValidatePeerCheck() error {
	if p.PeerErrThreshold > 0 && p.PeerMinDegraded > 0 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: peer_err_threshold, peer_min_degraded")
}

func (p RollbackPolicyConfig) ValidateInconclusive() error {
	if p.InconclusiveMax > 0 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: inconclusive_max")
}

func (p RollbackPolicyConfig) Validate() error {
	checks := []struct {
		name string
		ok   bool
	}{
		{"err_delta", p.ErrDelta > 0}, {"lat_ratio", p.LatRatio > 0}, {"min_sample", p.MinSample > 0},
		{"consecutive_err_max", p.ConsecutiveErrMax > 0}, {"drain", p.DrainDuration > 0},
		{"quarantine", p.QuarantineTTL > 0}, {"git_sync", p.GitSyncWindow > 0},
		{"breaker_window", p.BreakerWindow > 0}, {"max_per_window", p.MaxPerWindow > 0},
		{"window", p.RollbackWindow >= 0},
		{"abort_scale_down_delay_seconds (>= drain_seconds)", p.ScaleDownDelay >= p.DrainDuration},
	}
	var missing []string
	for _, c := range checks {
		if !c.ok {
			missing = append(missing, c.name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return sharederrors.NewDownstreamUnavailableError("automated-rollback policy not configured: " + strings.Join(missing, ", "))
}

type RollbackEvent struct {
	ID                string          `json:"-"`
	PublicID          string          `json:"publicId"`
	TenantID          string          `json:"tenantId"`
	ServiceName       string          `json:"serviceName"`
	RolloutID         string          `json:"rolloutId"`
	AbortedSHA        string          `json:"abortedSha"`
	TargetSHA         string          `json:"targetSha"`
	Mode              RollbackMode    `json:"mode"`
	Status            RollbackStatus  `json:"status"`
	Reason            string          `json:"reason"`
	RevertPRURL       string          `json:"revertPrUrl,omitempty"`
	ArgoCDSyncedSHA   string          `json:"argocdSyncedSha,omitempty"`
	QuarantinedPod    string          `json:"quarantinedPod,omitempty"`
	ForensicBundleRef string          `json:"forensicBundleRef,omitempty"`
	PageOutcome       PageOutcome     `json:"pageOutcome,omitempty"`
	Outcome           RollbackOutcome `json:"outcome,omitempty"`
	StableAt          *time.Time      `json:"stableAt,omitempty"`
	GitSyncedAt       *time.Time      `json:"gitSyncedAt,omitempty"`
	OutcomeAt         *time.Time      `json:"outcomeAt,omitempty"`
	FastTracked       bool            `json:"fastTracked"`
	DeployRunID       string          `json:"deployRunId,omitempty"`
	ImageDigest       string          `json:"imageDigest,omitempty"`
	CorrelationID     string          `json:"correlationId,omitempty"`
	Version           int64           `json:"version"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
}

type ServiceFreeze struct {
	ID                    string       `json:"-"`
	TenantID              string       `json:"tenantId"`
	ServiceName           string       `json:"serviceName"`
	FrozenUntilNewSHA     bool         `json:"frozenUntilNewSha"`
	LastRolledBackSHA     string       `json:"lastRolledBackSha,omitempty"`
	RolledBackSHAs        []string     `json:"rolledBackShas"`
	RollbackCountInWindow int          `json:"rollbackCountInWindow"`
	WindowStartedAt       time.Time    `json:"windowStartedAt"`
	BreakerState          BreakerState `json:"breakerState"`
	LastResetBy           string       `json:"lastResetBy,omitempty"`
	LastResetReason       string       `json:"lastResetReason,omitempty"`
	CorrelationID         string       `json:"correlationId,omitempty"`
	Version               int64        `json:"version"`
	CreatedAt             time.Time    `json:"createdAt"`
	UpdatedAt             time.Time    `json:"updatedAt"`
}

type PreflightInput struct {
	TenantID                   string    `json:"tenantId,omitempty"`
	DeployRunID                string    `json:"deployRunId,omitempty"`
	ServiceName                string    `json:"serviceName"`
	TargetSHA                  string    `json:"targetSha"`
	FirstDeploy                bool      `json:"firstDeploy,omitempty"`
	ApprovedByRole             string    `json:"approvedByRole,omitempty"`
	PrincipalRoles             []string  `json:"-"`
	ApprovalRequestedAt        time.Time `json:"approvalRequestedAt,omitempty"`
	HasContractMigration       bool      `json:"hasContractMigration"`
	RemovesStableConfigKeys    bool      `json:"removesStableConfigKeys"`
	AllCanaryStepsHaveAnalysis bool      `json:"allCanaryStepsHaveAnalysis"`
	StableHealthy              bool      `json:"stableHealthy"`
}

type PreflightDecision struct {
	CanaryEligible bool          `json:"canaryEligible"`
	Allowed        bool          `json:"allowed"`
	Path           PreflightPath `json:"path"`
	Reasons        []string      `json:"reasons"`
}

type SignalInput struct {
	TenantID                  string       `json:"tenantId,omitempty"`
	ServiceName               string       `json:"serviceName"`
	RolloutID                 string       `json:"rolloutId"`
	CanarySHA                 string       `json:"canarySha"`
	StableSHA                 string       `json:"stableSha"`
	SampleSize                int          `json:"sampleSize"`
	CanaryErrorRatio          float64      `json:"canaryErrorRatio"`
	StableErrorRatio          float64      `json:"stableErrorRatio"`
	CanaryP99Ms               float64      `json:"canaryP99Ms"`
	StableP99Ms               float64      `json:"stableP99Ms"`
	PodUnhealthy              bool         `json:"podUnhealthy"`
	SignalErrored             bool         `json:"signalErrored"`
	ConsecutiveErrors         int          `json:"consecutiveErrors,omitempty"`
	SyntheticProbesConfigured bool         `json:"syntheticProbesConfigured"`
	Dependency                string       `json:"dependency,omitempty"`
	CanarySaturation          float64      `json:"canarySaturation,omitempty"`
	SaturationObserved        bool         `json:"saturationObserved,omitempty"`
	SaturationErrored         bool         `json:"saturationErrored,omitempty"`
	SLOSegments               []SegmentSLO `json:"sloSegments,omitempty"`
	SoakElapsedSeconds        int          `json:"soakElapsedSeconds,omitempty"`
	ProbeFailed               bool         `json:"-"`
}

type SignalDecision struct {
	Verdict        SignalVerdict `json:"verdict"`
	ShouldAbort    bool          `json:"shouldAbort"`
	PauseForHuman  bool          `json:"pauseForHuman"`
	Reason         string        `json:"reason"`
	RuleID         RuleID        `json:"ruleId"`
	ErrorRatioDiff float64       `json:"errorRatioDiff"`
	LatencyRatio   float64       `json:"latencyRatio"`
}

type TriggerRollbackInput struct {
	TenantID                      string       `json:"tenantId,omitempty"`
	DeployRunID                   string       `json:"deployRunId,omitempty"`
	ImageDigest                   string       `json:"-"`
	ServiceName                   string       `json:"serviceName"`
	RolloutID                     string       `json:"rolloutId"`
	AbortedSHA                    string       `json:"abortedSha"`
	TargetSHA                     string       `json:"targetSha"`
	Mode                          RollbackMode `json:"mode"`
	Reason                        string       `json:"reason"`
	RevisionsBehind               int          `json:"revisionsBehind,omitempty"`
	NewWritesReadableByOldVersion bool         `json:"newWritesReadableByOldVersion"`
	QuarantinePod                 bool         `json:"quarantinePod,omitempty"`
	HeapDumpApprovedBy            string       `json:"heapDumpApprovedBy,omitempty"`
	FeatureFlags                  []string     `json:"featureFlags,omitempty"`
	CorrelationID                 string       `json:"-"`
}

type DeployRunRef struct {
	RunID           string `json:"runId"`
	ServiceName     string `json:"serviceName"`
	Environment     string `json:"environment"`
	ImageRepository string `json:"imageRepository"`
	ImageDigest     string `json:"imageDigest"`
	CommitSHA       string `json:"commitSha"`
	Ref             string `json:"ref,omitempty"`
}

type RollbackTargetPreview struct {
	DeployRunID string        `json:"deployRunId"`
	ServiceName string        `json:"serviceName"`
	Environment string        `json:"environment"`
	Current     DeployRunRef  `json:"current"`
	Target      *DeployRunRef `json:"target"`
	CanRollBack bool          `json:"canRollBack"`
	Reason      string        `json:"reason,omitempty"`
}

type ReconcileGitInput struct {
	TenantID        string `json:"-"`
	PublicID        string `json:"-"`
	RevertPRURL     string `json:"revertPrUrl"`
	MergedSHA       string `json:"mergedSha"`
	ArgoCDSyncedSHA string `json:"argocdSyncedSha"`
	RolloutHealthy  bool   `json:"rolloutHealthy"`
	ExpectedVersion int64  `json:"-"`
}

type ResetBreakerInput struct {
	TenantID        string `json:"-"`
	ServiceName     string `json:"-"`
	ApprovedBy      string `json:"approvedBy"`
	RootCause       string `json:"rootCause"`
	ExpectedVersion int64  `json:"-"`
}

const GitProviderGitLab = "gitlab"

const ActiveRolloutConstraint = "rb_events_active_rollout_uq"

var ErrRolloutAlreadyRollingBack = &sharederrors.ApplicationError{
	StatusCode: 409, CanonicalCode: "ROLLOUT_ALREADY_ROLLING_BACK", Message: "a rollback is already in progress for this rollout",
}

var ErrRollbackTerminal = &sharederrors.ApplicationError{
	StatusCode: 409, CanonicalCode: "ROLLBACK_TERMINAL", Message: "rollback is already in a terminal state",
}

func (s RollbackStatus) IsTerminal() bool {
	return s == RollbackStatusRolledBack || s == RollbackStatusFailed
}

const (
	ForensicBackendS3  = "s3"
	ForensicBackendGCS = "gcs"
)

type ForensicArtifact string

const (
	ForensicArtifactLogs     ForensicArtifact = "logs"
	ForensicArtifactTraces   ForensicArtifact = "traces"
	ForensicArtifactProfiles ForensicArtifact = "profiles"
	ForensicArtifactHeapDump ForensicArtifact = "heap_dump"
)

const (
	QuarantineLabelKey           = "idp.io/quarantine"
	QuarantineExpiryAnnotation   = "idp.io/quarantine-expires-at"
	QuarantineFieldManager       = "idp-automated-rollback"
	QuarantinedRoutingLabelValue = "quarantined"
	ManagedByLabelKey            = "app.kubernetes.io/managed-by"
	OwnerFeatureLabelKey         = "idp.io/owner-feature"
	OwnerFeatureLabelValue       = "automated-rollback"
	TenantLabelKey               = "idp.io/tenant"
)

type QuarantinedPod struct {
	Name      string
	RolloutID string
	ExpiresAt time.Time
}

type CanaryPod struct {
	Name string
	IP   string
}

type ForensicCaptureRequest struct {
	TenantID           string
	ServiceName        string
	RolloutID          string
	PublicID           string
	Pod                CanaryPod
	Artifacts          []ForensicArtifact
	HeapDumpApprovedBy string
}

type PeerSample struct {
	Service    string
	ErrorRatio float64
}

type ForensicBundle struct {
	BundleRef        string   `json:"bundleRef"`
	QuarantinedPod   string   `json:"quarantinedPod,omitempty"`
	LogsCaptured     bool     `json:"logsCaptured"`
	TracesCaptured   bool     `json:"tracesCaptured"`
	ProfilesCaptured bool     `json:"profilesCaptured"`
	Notes            []string `json:"notes,omitempty"`
}
