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
	AgentID           string `json:"agent_id,omitempty"`
	DelegatingSubject string `json:"delegating_subject,omitempty"`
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
