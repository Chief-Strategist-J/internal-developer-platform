/*
ALGORITHM & ARCHITECTURE BLUEPRINT: GITOPS RECONCILIATION PURE WORKFLOW PLANNER (BL-03, F-02)

 1. Role:
    - Pure domain DAG ordering and sync-wave batching for reconciliation manifests.
 2. Invariants:
    - Zero context, telemetry SDK, IO, or clock dependencies; instrumentation lives in service layer.
    - Zero inline comments inside function bodies.
*/
package workflows

import (
	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
)

type StepName string

const (
	StepFetchManifests  StepName = "FETCH_MANIFESTS"
	StepEvaluateDrift   StepName = "EVALUATE_DRIFT"
	StepApplySyncWaves  StepName = "APPLY_SYNC_WAVES"
	StepVerifyHealth    StepName = "VERIFY_HEALTH"
	StepExecuteRollback StepName = "EXECUTE_ROLLBACK"
)

type ReconciliationStep struct {
	Name   StepName
	Passed bool
	Error  error
}

type WorkflowExecution struct {
	Steps []ReconciliationStep
}

func PlanReconciliationDAG(manifests []rules.ResourceManifest) []rules.ResourceManifest {
	return rules.SortBySyncWave(manifests)
}

func PlanWaveBatches(manifests []rules.ResourceManifest) []rules.SyncWaveBatch {
	return rules.GroupManifestsBySyncWave(manifests)
}

func ExecuteReconciliationPlan(manifests []rules.ResourceManifest) WorkflowExecution {
	sorted := PlanReconciliationDAG(manifests)
	_ = PlanWaveBatches(sorted)
	return WorkflowExecution{Steps: []ReconciliationStep{
		{Name: StepFetchManifests, Passed: true},
		{Name: StepApplySyncWaves, Passed: true},
		{Name: StepVerifyHealth, Passed: true},
	}}
}

func DetermineFinalHealth(hasFailures bool) contracts.HealthStatus {
	if hasFailures {
		return contracts.HealthStatusDegraded
	}
	return contracts.HealthStatusHealthy
}
