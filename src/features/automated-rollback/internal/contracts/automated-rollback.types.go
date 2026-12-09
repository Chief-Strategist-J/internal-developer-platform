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

type RuleID string

const (
	RuleIDRB01 RuleID = "RB-01"
	RuleIDRB02 RuleID = "RB-02"
	RuleIDRB03 RuleID = "RB-03"
	RuleIDRB04 RuleID = "RB-04"
	RuleIDRB05 RuleID = "RB-05"
	RuleIDRB06 RuleID = "RB-06"
	RuleIDRB07 RuleID = "RB-07"
	RuleIDRB08 RuleID = "RB-08"
	RuleIDRB09 RuleID = "RB-09"
	RuleIDRB10 RuleID = "RB-10"
	RuleIDRB11 RuleID = "RB-11"
	RuleIDEC04 RuleID = "EC-R04"
)

type SignalID string

const (
	SignalS1 SignalID = "S1"
	SignalS2 SignalID = "S2"
	SignalS3 SignalID = "S3"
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
	StepIsolateQuarantinePod StepName = "isolate_quarantined_pod"
	StepScaleDownCanary      StepName = "scale_down_canary"
	StepOpenSignedRevertPR   StepName = "open_signed_revert_pr"
	StepFreezeServiceSHA     StepName = "freeze_service_sha"
	StepVerifyArgoCDConverge StepName = "verify_argocd_convergence"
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
		{"window", p.RollbackWindow >= 0}, {"inconclusive_max", p.InconclusiveMax > 0},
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
	ID                string         `json:"-"`
	PublicID          string         `json:"publicId"`
	TenantID          string         `json:"tenantId"`
	ServiceName       string         `json:"serviceName"`
	RolloutID         string         `json:"rolloutId"`
	AbortedSHA        string         `json:"abortedSha"`
	TargetSHA         string         `json:"targetSha"`
	Mode              RollbackMode   `json:"mode"`
	Status            RollbackStatus `json:"status"`
	Reason            string         `json:"reason"`
	RevertPRURL       string         `json:"revertPrUrl,omitempty"`
	ArgoCDSyncedSHA   string         `json:"argocdSyncedSha,omitempty"`
	QuarantinedPod    string         `json:"quarantinedPod,omitempty"`
	ForensicBundleRef string         `json:"forensicBundleRef,omitempty"`
	FastTracked       bool           `json:"fastTracked"`
	CorrelationID     string         `json:"correlationId,omitempty"`
	Version           int64          `json:"version"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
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
	TenantID                   string `json:"tenantId,omitempty"`
	ServiceName                string `json:"serviceName"`
	TargetSHA                  string `json:"targetSha"`
	HasContractMigration       bool   `json:"hasContractMigration"`
	RemovesStableConfigKeys    bool   `json:"removesStableConfigKeys"`
	AllCanaryStepsHaveAnalysis bool   `json:"allCanaryStepsHaveAnalysis"`
	StableHealthy              bool   `json:"stableHealthy"`
}

type PreflightDecision struct {
	CanaryEligible bool          `json:"canaryEligible"`
	Allowed        bool          `json:"allowed"`
	Path           PreflightPath `json:"path"`
	Reasons        []string      `json:"reasons"`
}

type SignalInput struct {
	TenantID                  string  `json:"tenantId,omitempty"`
	ServiceName               string  `json:"serviceName"`
	RolloutID                 string  `json:"rolloutId"`
	CanarySHA                 string  `json:"canarySha"`
	StableSHA                 string  `json:"stableSha"`
	SampleSize                int     `json:"sampleSize"`
	CanaryErrorRatio          float64 `json:"canaryErrorRatio"`
	StableErrorRatio          float64 `json:"stableErrorRatio"`
	CanaryP99Ms               float64 `json:"canaryP99Ms"`
	StableP99Ms               float64 `json:"stableP99Ms"`
	PodUnhealthy              bool    `json:"podUnhealthy"`
	SignalErrored             bool    `json:"signalErrored"`
	ConsecutiveErrors         int     `json:"consecutiveErrors,omitempty"`
	SyntheticProbesConfigured bool    `json:"syntheticProbesConfigured"`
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
	ServiceName                   string       `json:"serviceName"`
	RolloutID                     string       `json:"rolloutId"`
	AbortedSHA                    string       `json:"abortedSha"`
	TargetSHA                     string       `json:"targetSha"`
	Mode                          RollbackMode `json:"mode"`
	Reason                        string       `json:"reason"`
	RevisionsBehind               int          `json:"revisionsBehind,omitempty"`
	NewWritesReadableByOldVersion bool         `json:"newWritesReadableByOldVersion"`
	QuarantinePod                 bool         `json:"quarantinePod,omitempty"`
	CorrelationID                 string       `json:"-"`
}

type ReconcileGitInput struct {
	TenantID        string `json:"-"`
	PublicID        string `json:"-"`
	RevertPRURL     string `json:"revertPrUrl"`
	MergedSHA       string `json:"mergedSha"`
	ArgoCDSyncedSHA string `json:"argocdSyncedSha"`
	RolloutHealthy  bool   `json:"rolloutHealthy"`
}

type ResetBreakerInput struct {
	TenantID    string `json:"-"`
	ServiceName string `json:"-"`
	ApprovedBy  string `json:"approvedBy"`
	RootCause   string `json:"rootCause"`
}

type ForensicBundle struct {
	BundleRef        string   `json:"bundleRef"`
	QuarantinedPod   string   `json:"quarantinedPod,omitempty"`
	LogsCaptured     bool     `json:"logsCaptured"`
	TracesCaptured   bool     `json:"tracesCaptured"`
	ProfilesCaptured bool     `json:"profilesCaptured"`
	Notes            []string `json:"notes,omitempty"`
}
