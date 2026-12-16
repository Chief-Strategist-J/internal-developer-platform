/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SHARED KERNEL ORCHESTRATION TYPES (H-30, H-31, H-84, O-10, O-51)

 1. Role:
    - Declares pure value types for cross-feature durable orchestration: Process, Stage,
    StepNode, StepContractRef, Gate, Join, FailureClass, PolicyAction, FailurePolicy,
    PolicyProfile, StepTask, StepOutcome, OnBehalfOfClaim, InstanceStatus, RuleTable,
    and the H-31 PortError-to-FailureClass mapping helpers.
 2. Invariants:
    - ZERO Temporal SDK imports; ZERO IO, HTTP, SQL, or infra imports (H-84).
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package orchestration

import (
	"time"

	"internal-developer-platform/src/shared/kernel"
)

type FailureClass string

const (
	ClassNotFound   FailureClass = "notFound"
	ClassConflict   FailureClass = "conflict"
	ClassTransient  FailureClass = "transient"
	ClassThrottled  FailureClass = "throttled"
	ClassUnknown    FailureClass = "unknown"
	ClassCredential FailureClass = "credential"
	ClassInvalid    FailureClass = "invalid"
	ClassRejected   FailureClass = "rejected"
	ClassDeadline   FailureClass = "deadline"
	ClassLost       FailureClass = "lost"
	ClassCancelled  FailureClass = "cancelled"
)

type PolicyAction string

const (
	ActionRetry        PolicyAction = "retry"
	ActionWaitAndRetry PolicyAction = "waitAndRetry"
	ActionResolve      PolicyAction = "resolve"
	ActionSkip         PolicyAction = "skip"
	ActionAlternate    PolicyAction = "alternate"
	ActionCompensate   PolicyAction = "compensate"
	ActionPause        PolicyAction = "pause"
	ActionEscalate     PolicyAction = "escalate"
	ActionFail         PolicyAction = "fail"
	ActionPark         PolicyAction = "park"
)

type PriorityClass string

const (
	PriorityCritical   PriorityClass = "critical"
	PriorityNormal     PriorityClass = "normal"
	PriorityBackground PriorityClass = "background"
)

type GateKind string

const (
	GateSignal    GateKind = "signal"
	GateApproval  GateKind = "approval"
	GateTimer     GateKind = "timer"
	GateCondition GateKind = "condition"
)

type JoinRule string

const (
	JoinAll     JoinRule = "all"
	JoinAny     JoinRule = "any"
	JoinQuorum  JoinRule = "quorum"
	JoinCollect JoinRule = "collect"
)

type InstanceState string

const (
	StatePending     InstanceState = "pending"
	StateRunning     InstanceState = "running"
	StatePaused      InstanceState = "paused"
	StateCompleting  InstanceState = "completing"
	StateCompleted   InstanceState = "completed"
	StateRejected    InstanceState = "rejected"
	StateCompensated InstanceState = "compensated"
	StateFailed      InstanceState = "failed"
	StateCancelled   InstanceState = "cancelled"
)

type StepContractRef struct {
	Provider     string
	Name         string
	MajorVersion int
}

func (r StepContractRef) String() string {
	return r.Provider + "." + r.Name + "@v" + itoaSimple(r.MajorVersion)
}

func itoaSimple(n int) string {
	if n <= 0 {
		return "1"
	}
	digits := [20]byte{}
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}

type Gate struct {
	ID        string
	Kind      GateKind
	Signal    string
	Timeout   time.Duration
	OnTimeout PolicyAction
	OnReject  PolicyAction
}

type Join struct {
	ID           string
	Of           []string
	Rule         JoinRule
	Quorum       int
	OnImpossible PolicyAction
}

type FailurePolicy struct {
	Rules map[FailureClass]PolicyAction
}

type PolicyProfile struct {
	Name     string
	Version  string
	Policies FailurePolicy
}

type StepNode struct {
	ID           string
	Stage        string
	Uses         StepContractRef
	After        []string
	Needs        []string
	When         string
	Lock         string
	SerializeBy  string
	Priority     PriorityClass
	Optional     bool
	Pivot        bool
	Compensation string
	Lookup       string
	Timeout      time.Duration
	Policies     FailurePolicy
}

type Stage struct {
	ID                string
	Steps             []StepNode
	CompensationScope bool
	Overlap           bool
}

type ProcessDefaults struct {
	PolicyProfile string
	Priority      PriorityClass
	Deadline      time.Duration
}

type Process struct {
	ID                  string
	Version             string
	Owner               string
	BusinessKeyTemplate string
	Stages              []Stage
	Defaults            ProcessDefaults
	PivotStepID         string
}

type OnBehalfOfClaim struct {
	Actor     string    `json:"actor"`
	Subject   string    `json:"subject"`
	TenantID  string    `json:"tenant_id"`
	Audience  string    `json:"audience"`
	StepKey   string    `json:"step_key"`
	Scopes    []string  `json:"scopes,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	Signature string    `json:"signature"`
}

type StepTask struct {
	ProcessID      string          `json:"process_id"`
	ProcessVersion string          `json:"process_version"`
	InstanceID     string          `json:"instance_id"`
	TenantID       string          `json:"tenant_id"`
	StepID         string          `json:"step_id"`
	StepContract   string          `json:"step_contract"`
	IdempotencyKey string          `json:"idempotency_key"`
	FencingToken   int64           `json:"fencing_token"`
	Deadline       time.Time       `json:"deadline"`
	Traceparent    string          `json:"traceparent,omitempty"`
	OnBehalfOf     OnBehalfOfClaim `json:"on_behalf_of"`
	Payload        []byte          `json:"payload"`
}

type StepOutcome struct {
	Succeeded         bool          `json:"succeeded"`
	Class             FailureClass  `json:"class,omitempty"`
	AttemptsExhausted bool          `json:"attempts_exhausted,omitempty"`
	RetryAfter        time.Duration `json:"retry_after,omitempty"`
	Reason            string        `json:"reason,omitempty"`
	Degraded          bool          `json:"degraded,omitempty"`
	Output            []byte        `json:"output,omitempty"`
}

type InstanceStatus struct {
	InstanceID      string        `json:"instance_id"`
	RunID           string        `json:"run_id"`
	ProcessID       string        `json:"process_id"`
	Version         string        `json:"version"`
	TenantID        string        `json:"tenant_id"`
	State           InstanceState `json:"state"`
	CurrentStage    string        `json:"current_stage"`
	PivotReached    bool          `json:"pivot_reached"`
	StagesCompleted []string      `json:"stages_completed,omitempty"`
	StartedAt       time.Time     `json:"started_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
	OutcomeReason   string        `json:"outcome_reason,omitempty"`
}

type RuleRow[S any, R any] struct {
	ID       string
	Priority int
	Match    func(state S, now time.Time) bool
	Result   R
}

type RuleTable[S any, R any] struct {
	Rows []RuleRow[S, R]
}

func (t RuleTable[S, R]) Evaluate(state S, now time.Time) (R, string, bool) {
	var zero R
	bestIdx := -1
	for i, row := range t.Rows {
		if row.Match != nil && row.Match(state, now) {
			if bestIdx == -1 || row.Priority > t.Rows[bestIdx].Priority {
				bestIdx = i
			}
		}
	}
	if bestIdx == -1 {
		return zero, "", false
	}
	return t.Rows[bestIdx].Result, t.Rows[bestIdx].ID, true
}

func PortErrorToFailureClass(kind kernel.PortErrorKind) FailureClass {
	switch kind {
	case kernel.PortErrorNotFound:
		return ClassNotFound
	case kernel.PortErrorConflict:
		return ClassConflict
	case kernel.PortErrorUnavailable:
		return ClassTransient
	case kernel.PortErrorThrottled:
		return ClassThrottled
	case kernel.PortErrorUnknown:
		return ClassUnknown
	case kernel.PortErrorCredential:
		return ClassCredential
	case kernel.PortErrorInvalid, kernel.PortErrorInternal:
		return ClassInvalid
	case kernel.PortErrorRejected:
		return ClassRejected
	default:
		return ClassInvalid
	}
}

func FailureClassToHTTPStatus(class FailureClass) int {
	switch class {
	case ClassNotFound:
		return 404
	case ClassConflict:
		return 409
	case ClassTransient:
		return 503
	case ClassThrottled:
		return 429
	case ClassUnknown, ClassDeadline:
		return 504
	case ClassCredential:
		return 502
	case ClassRejected:
		return 422
	default:
		return 500
	}
}
