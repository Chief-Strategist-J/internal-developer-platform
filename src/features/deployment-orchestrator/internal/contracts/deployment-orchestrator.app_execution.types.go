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
)

type AppExecutionLimits struct {
	DeadlineSeconds int
	LeaseSeconds    int
	BatchSize       int
}
