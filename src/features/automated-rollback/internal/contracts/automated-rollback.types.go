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

import "time"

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
	TenantID                  string `json:"tenantId,omitempty"`
	ServiceName               string `json:"serviceName"`
	TargetSHA                 string `json:"targetSha"`
	HasContractMigration      bool   `json:"hasContractMigration"`
	RemovesStableConfigKeys   bool   `json:"removesStableConfigKeys"`
	AllCanaryStepsHaveAnalysis bool  `json:"allCanaryStepsHaveAnalysis"`
	StableHealthy             bool   `json:"stableHealthy"`
}

type PreflightDecision struct {
	CanaryEligible bool     `json:"canaryEligible"`
	Allowed        bool     `json:"allowed"`
	Path           string   `json:"path"`
	Reasons        []string `json:"reasons"`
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
	RuleID         string        `json:"ruleId"`
	ErrorRatioDiff float64       `json:"errorRatioDiff"`
	LatencyRatio   float64       `json:"latencyRatio"`
}

type TriggerRollbackInput struct {
	TenantID                     string       `json:"tenantId,omitempty"`
	ServiceName                  string       `json:"serviceName"`
	RolloutID                    string       `json:"rolloutId"`
	AbortedSHA                   string       `json:"abortedSha"`
	TargetSHA                    string       `json:"targetSha"`
	Mode                         RollbackMode `json:"mode"`
	Reason                       string       `json:"reason"`
	RevisionsBehind              int          `json:"revisionsBehind,omitempty"`
	NewWritesReadableByOldVersion bool        `json:"newWritesReadableByOldVersion"`
	QuarantinePod                bool         `json:"quarantinePod,omitempty"`
	CorrelationID                string       `json:"-"`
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
	BundleRef       string   `json:"bundleRef"`
	QuarantinedPod  string   `json:"quarantinedPod,omitempty"`
	LogsCaptured    bool     `json:"logsCaptured"`
	TracesCaptured  bool     `json:"tracesCaptured"`
	ProfilesCaptured bool    `json:"profilesCaptured"`
	Notes           []string `json:"notes,omitempty"`
}
