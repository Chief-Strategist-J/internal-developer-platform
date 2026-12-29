/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION CONTRACTS (V.3 role 02)

 1. Role:
    - Status, phase, failure category and event names of application deployments, as published in the OpenAPI document.
 2. Invariants:
    - Values match the OpenAPI enums and the database status constraint; zero inline comments below this header.
*/
package contracts

const (
	DeploymentPending        = "PENDING"
	DeploymentHealthChecking = "HEALTH_CHECKING"
	DeploymentSucceeded      = "SUCCEEDED"
	DeploymentFailed         = "FAILED"
	DeploymentCancelled      = "CANCELLED"

	PhaseValidate    = "VALIDATE"
	PhasePullImage   = "PULL_IMAGE"
	PhaseStart       = "START"
	PhaseHealthCheck = "HEALTH_CHECK"
	PhaseNetwork     = "NETWORK"
	PhaseSkipped     = "SKIPPED"

	PhaseRunning   = "RUNNING"
	PhaseSucceeded = "SUCCEEDED"
	PhaseFailed    = "FAILED"

	FailureImagePull           = "IMAGE_PULL_FAILED"
	FailureContainerStart      = "CONTAINER_START_FAILED"
	FailureHealthCheck         = "HEALTH_CHECK_FAILED"
	FailurePolicyRejected      = "POLICY_REJECTED"
	FailureResourceUnavailable = "RESOURCE_UNAVAILABLE"
	FailureTimeout             = "TIMEOUT"
	FailureCancelled           = "CANCELLED"
	FailureUnknown             = "UNKNOWN"

	MaxFailureMessageLen = 2000

	EventAppDeploymentRequested = "deployment-orchestrator.app-deployment.requested.v1"
	EventAppDeploymentSucceeded = "deployment-orchestrator.app-deployment.succeeded.v1"
	EventAppDeploymentFailed    = "deployment-orchestrator.app-deployment.failed.v1"
	EventAppDeploymentCancelled = "deployment-orchestrator.app-deployment.cancelled.v1"

	EventAppDeploymentApprovalRequested = "deployment-orchestrator.app-deployment.approval_requested.v1"
	EventAppDeploymentApproved          = "deployment-orchestrator.app-deployment.approved.v1"
	EventAppDeploymentRejected          = "deployment-orchestrator.app-deployment.rejected.v1"

	DeploymentAwaitingApproval = "AWAITING_APPROVAL"
	DeploymentRejected         = "REJECTED"
	FailureApprovalRejected    = "APPROVAL_REJECTED"
	RuleSelfApproval           = "deployment-orchestrator.approver-differs-from-requester"
	MaxApprovalReasonLen       = 2000
)

type AppExecutionLimits struct {
	DeadlineSeconds int
	LeaseSeconds    int
	BatchSize       int
}

type ApprovalDecision struct {
	ActorID       string
	PlatformAdmin bool
	Approve       bool
	Reason        string
}

type RejectDeploymentRequest struct {
	Reason string `json:"reason"`
}

type AppNetworkPublication struct {
	TenantID    string
	ActorID     string
	Environment string
	ClusterID   string
	Namespace   string
	Service     string
	Port        int
	Network     DeploymentNetwork
}
