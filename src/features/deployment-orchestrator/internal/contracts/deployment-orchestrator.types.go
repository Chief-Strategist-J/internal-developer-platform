/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR TYPES (V.3 role 04)

 1. Role:
    - Strictly typed request, state, stage result, and persistence contracts for deployment orchestration.
 2. Invariants:
    - Zero untyped containers; zero inline comments below this header.
*/
package contracts

import "time"

type RunStatus string

const (
	RunStatusPending       RunStatus = "PENDING"
	RunStatusCheckingGates RunStatus = "CHECKING_GATES"
	RunStatusProvisioning  RunStatus = "PROVISIONING"
	RunStatusDeploying     RunStatus = "DEPLOYING"
	RunStatusReady         RunStatus = "READY"
	RunStatusBlocked       RunStatus = "BLOCKED"
	RunStatusFailed        RunStatus = "FAILED"
)

type StageStatus string

const (
	StageStatusPassed  StageStatus = "PASSED"
	StageStatusBlocked StageStatus = "BLOCKED"
	StageStatusFailed  StageStatus = "FAILED"
	StageStatusQueued  StageStatus = "QUEUED"
)

type DeployRequest struct {
	TenantID          string `json:"tenant_id"`
	ServiceName       string `json:"service_name"`
	Namespace         string `json:"namespace"`
	Environment       string `json:"environment"`
	ImageRepository   string `json:"image_repository"`
	ImageDigest       string `json:"image_digest"`
	Port              int    `json:"port"`
	Replicas          int    `json:"replicas"`
	Strategy          string `json:"strategy"`
	Wait              bool   `json:"wait"`
	SessionID         string `json:"session_id,omitempty"`
	RepositoryID      string `json:"repository_id,omitempty"`
	Ref               string `json:"ref,omitempty"`
	CommitSHA         string `json:"commit_sha,omitempty"`
	AgentID           string `json:"agent_id,omitempty"`
	DelegatingSubject string `json:"delegating_subject,omitempty"`
}

type Workload struct {
	Namespace    string `json:"namespace"`
	Name         string `json:"name"`
	Image        string `json:"image"`
	Desired      int32  `json:"desired"`
	Ready        int32  `json:"ready"`
	Managed      bool   `json:"managed"`
	RepositoryID string `json:"repository_id,omitempty"`
	Ref          string `json:"ref,omitempty"`
	CommitSHA    string `json:"commit_sha,omitempty"`
}

type WorkloadInventory struct {
	Cluster   string     `json:"cluster"`
	Workloads []Workload `json:"workloads"`
	Truncated bool       `json:"truncated"`
	ScannedAt time.Time  `json:"scanned_at"`
}

type StageResult struct {
	Stage      string      `json:"stage"`
	Status     StageStatus `json:"status"`
	Message    string      `json:"message,omitempty"`
	DurationMs int64       `json:"duration_ms"`
}

type DeploymentRun struct {
	ID              string        `json:"id"`
	TenantID        string        `json:"tenant_id"`
	ServiceName     string        `json:"service_name"`
	Namespace       string        `json:"namespace"`
	Environment     string        `json:"environment"`
	ImageRepository string        `json:"image_repository"`
	ImageDigest     string        `json:"image_digest"`
	Port            int           `json:"port"`
	Replicas        int           `json:"replicas"`
	Strategy        string        `json:"strategy"`
	Status          RunStatus     `json:"status"`
	EndpointURL     string        `json:"endpoint_url,omitempty"`
	FailureReason   string        `json:"failure_reason,omitempty"`
	Stages          []StageResult `json:"stages"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
}

type StepResultRecord struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	StepKey      string `json:"step_key"`
	StepContract string `json:"step_contract"`
	OutcomeClass string `json:"outcome_class"`
	Reason       string `json:"reason"`
	Succeeded    bool   `json:"succeeded"`
	OutputJSON   []byte `json:"output_json"`
	FencingToken int64  `json:"fencing_token"`
}

type ProcessOutcomeRecord struct {
	ID          string        `json:"id"`
	TenantID    string        `json:"tenant_id"`
	ProcessID   string        `json:"process_id"`
	InstanceID  string        `json:"instance_id"`
	RunID       string        `json:"run_id"`
	Outcome     string        `json:"outcome"`
	Reason      string        `json:"reason"`
	EndpointURL string        `json:"endpoint_url"`
	Stages      []StageResult `json:"stages"`
	RecordedAt  time.Time     `json:"recorded_at"`
}

type OutboxEventRecord struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	AggregateID   string    `json:"aggregate_id"`
	EventType     string    `json:"event_type"`
	SchemaVersion string    `json:"schema_version"`
	Visibility    string    `json:"visibility"`
	PayloadJSON   []byte    `json:"payload_json"`
	OccurredAt    time.Time `json:"occurred_at"`
}

type DeployWorkflowInput struct {
	Run             DeploymentRun `json:"run"`
	Request         DeployRequest `json:"request"`
	HasIdentityGate bool          `json:"has_identity_gate"`
	HasPostDeploy   bool          `json:"has_post_deploy"`
	ProcessID       string        `json:"process_id"`
	Actor           string        `json:"actor"`
	Subject         string        `json:"subject"`
}

type DeployWorkflowOutput struct {
	Run     DeploymentRun `json:"run"`
	Outcome string        `json:"outcome"`
	ErrKind string        `json:"err_kind,omitempty"`
	Reason  string        `json:"reason,omitempty"`
}
