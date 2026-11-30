/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROGRESSIVE CANARY ROLLOUT WORKFLOW (V.3 role 04, P0-01..P0-08, P0-12)

 1. Purpose:
    - Coordinates progressive delivery across Traffic, Orchestrator, Analysis, DRGuard, and Repository ports.
    - Enforces Invariant P0-03 (readiness before traffic shift; traffic-zero + drain + zero-RPS verification before pod scale-down).
    - Enforces Invariant P0-04 (automated abort on metric breach) and Case 03 (minSamples threshold).
 2. Invariants:
    - Zero inline comments below header.
*/

package workflows

import (
	"context"
	"fmt"
	"time"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/errors"
)

const CanaryDrainRPSQuery = `sum(rate(istio_requests_total{destination_workload_suffix="canary"}[1m]))`

type CanaryRolloutWorkflow struct {
	traffic      ports.TrafficPort
	orchestrator ports.OrchestratorPort
	analysis     ports.AnalysisPort
	repo         ports.RepositoryPort
	drGuard      ports.DRGuardPort
	policy       contracts.CanaryPolicyConfig
}

func NewCanaryRolloutWorkflow(
	traffic ports.TrafficPort,
	orchestrator ports.OrchestratorPort,
	analysis ports.AnalysisPort,
	repo ports.RepositoryPort,
	drGuard ports.DRGuardPort,
) *CanaryRolloutWorkflow {
	return NewCanaryRolloutWorkflowWithPolicy(traffic, orchestrator, analysis, repo, drGuard, contracts.CanaryPolicyConfig{
		MinSamples: 1,
	})
}

func NewCanaryRolloutWorkflowWithPolicy(
	traffic ports.TrafficPort,
	orchestrator ports.OrchestratorPort,
	analysis ports.AnalysisPort,
	repo ports.RepositoryPort,
	drGuard ports.DRGuardPort,
	policy contracts.CanaryPolicyConfig,
) *CanaryRolloutWorkflow {
	if policy.MinSamples <= 0 {
		policy.MinSamples = 1
	}
	return &CanaryRolloutWorkflow{
		traffic:      traffic,
		orchestrator: orchestrator,
		analysis:     analysis,
		repo:         repo,
		drGuard:      drGuard,
		policy:       policy,
	}
}

func (w *CanaryRolloutWorkflow) ExecuteStepProgression(ctx context.Context, tenantID, executionID string) error {
	exec, err := w.repo.GetExecution(ctx, tenantID, executionID)
	if err != nil {
		return err
	}
	plan, err := w.repo.GetPlan(ctx, tenantID, exec.PlanID)
	if err != nil {
		return err
	}

	if w.drGuard == nil {
		return w.abortRollout(ctx, tenantID, exec, "disaster recovery fencing guard unavailable: fail-closed")
	}
	fenced, fenceErr := w.drGuard.IsWorkloadFenced(ctx, tenantID, exec.WorkloadID)
	if fenceErr != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("disaster recovery fencing check failed closed: %v", fenceErr))
	}
	if fenced {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("disaster recovery fencing active for workload %s", exec.WorkloadID))
	}

	if exec.CurrentStepIndex >= len(plan.Steps) {
		return w.promoteRollout(ctx, tenantID, exec)
	}
	currentStep := plan.Steps[exec.CurrentStepIndex]

	if err := machines.ValidateTransition(exec.Status, contracts.RolloutStatusRoutingStep); err != nil {
		return err
	}
	if err := w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusRoutingStep, exec.CurrentStepIndex, exec.CurrentWeightPct, "", exec.Version); err != nil {
		return err
	}
	exec.Status = contracts.RolloutStatusRoutingStep
	exec.Version++

	health, err := w.orchestrator.GetCanaryHealth(ctx, tenantID, exec.WorkloadID)
	if err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("failed to get pod health: %v", err))
	}
	if err := rules.ValidateCanaryReadiness(health); err != nil {
		return w.abortRollout(ctx, tenantID, exec, err.Error())
	}

	if err := w.traffic.SetTrafficWeight(ctx, tenantID, exec.WorkloadID, currentStep.WeightPct); err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("failed to shift traffic weight: %v", err))
	}

	if err := machines.ValidateTransition(exec.Status, contracts.RolloutStatusAnalyzing); err != nil {
		return err
	}
	if err := w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusAnalyzing, exec.CurrentStepIndex, currentStep.WeightPct, "", exec.Version); err != nil {
		return err
	}
	exec.Status = contracts.RolloutStatusAnalyzing
	exec.CurrentWeightPct = currentStep.WeightPct
	exec.Version++

	metricQuery := "sum(rate(http_requests_total{status=~'5..'}[1m])) / sum(rate(http_requests_total[1m])) * 100"
	samples, err := w.analysis.QueryMetricSamples(ctx, tenantID, exec.WorkloadID, metricQuery, 1*time.Minute)
	if err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("metric query failed: %v", err))
	}

	minSamples := plan.MinSamples
	if minSamples <= 0 {
		minSamples = w.policy.MinSamples
	}
	verdict, measuredVal, evalErr := rules.EvaluateMetricThreshold(samples, plan.FailureThreshold, minSamples)
	if evalErr != nil || verdict == contracts.AnalysisVerdictFail {
		reason := fmt.Sprintf("metric analysis failure: measured %.2f%% exceeds threshold %.2f%%", measuredVal, plan.FailureThreshold)
		if evalErr != nil {
			reason = fmt.Sprintf("metric analysis inconclusive: %v", evalErr)
		}
		_ = w.repo.RecordAnalysisRun(ctx, contracts.RolloutAnalysisRun{
			ID:             fmt.Sprintf("danly_%d", time.Now().UnixNano()),
			PublicID:       fmt.Sprintf("danly_%026x", time.Now().UnixNano()),
			TenantID:       tenantID,
			ExecutionID:    exec.ID,
			MetricName:     "error_rate",
			Query:          metricQuery,
			MeasuredValue:  measuredVal,
			ThresholdValue: plan.FailureThreshold,
			Verdict:        verdict,
			CorrelationID:  exec.CorrelationID,
			CreatedAt:      time.Now().UTC(),
		})
		return w.abortRollout(ctx, tenantID, exec, reason)
	}

	_ = w.repo.RecordAnalysisRun(ctx, contracts.RolloutAnalysisRun{
		ID:             fmt.Sprintf("danly_%d", time.Now().UnixNano()),
		PublicID:       fmt.Sprintf("danly_%026x", time.Now().UnixNano()),
		TenantID:       tenantID,
		ExecutionID:    exec.ID,
		MetricName:     "error_rate",
		Query:          metricQuery,
		MeasuredValue:  measuredVal,
		ThresholdValue: plan.FailureThreshold,
		Verdict:        contracts.AnalysisVerdictPass,
		CorrelationID:  exec.CorrelationID,
		CreatedAt:      time.Now().UTC(),
	})

	nextIndex := exec.CurrentStepIndex + 1
	if nextIndex >= len(plan.Steps) {
		return w.promoteRollout(ctx, tenantID, exec)
	}

	return w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusRoutingStep, nextIndex, currentStep.WeightPct, "", exec.Version)
}

func (w *CanaryRolloutWorkflow) abortRollout(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, reason string) error {
	_ = w.traffic.SetTrafficWeight(ctx, tenantID, exec.WorkloadID, 0)
	if err := waitWithContext(ctx, w.policy.AbortDrain); err != nil {
		_ = w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusAborting, exec.CurrentStepIndex, 0, reason+" (drain interrupted)", exec.Version)
		return errors.NewInternalError(fmt.Sprintf("rollout abort drain interrupted: %s", reason))
	}
	if drained := w.waitForZeroCanaryRPS(ctx, tenantID, exec.WorkloadID); !drained {
		drainMsg := fmt.Sprintf("%s (P0-03 drain timeout: active canary RPS > 0)", reason)
		_ = w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusAborting, exec.CurrentStepIndex, 0, drainMsg, exec.Version)
		return errors.NewInternalError(fmt.Sprintf("rollout abort held before pod teardown: %s", drainMsg))
	}
	_ = w.orchestrator.ScaleCanaryReplicas(ctx, tenantID, exec.WorkloadID, 0)
	_ = w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusAborted, exec.CurrentStepIndex, 0, reason, exec.Version)
	return errors.NewInternalError(fmt.Sprintf("rollout aborted: %s", reason))
}

func (w *CanaryRolloutWorkflow) waitForZeroCanaryRPS(ctx context.Context, tenantID, workloadID string) bool {
	deadline := time.Now().Add(w.policy.AbortMax)
	pollInterval := 25 * time.Millisecond
	if w.policy.AbortMax > 2*time.Second {
		pollInterval = 500 * time.Millisecond
	}
	for {
		samples, err := w.analysis.QueryMetricSamples(ctx, tenantID, workloadID, CanaryDrainRPSQuery, 1*time.Minute)
		if err == nil && isZeroRPS(samples) {
			return true
		}
		if w.policy.AbortMax <= 0 || time.Now().After(deadline) {
			return false
		}
		if waitErr := waitWithContext(ctx, pollInterval); waitErr != nil {
			return false
		}
	}
}

func isZeroRPS(samples []float64) bool {
	for _, s := range samples {
		if s > 0 {
			return false
		}
	}
	return true
}

func waitWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *CanaryRolloutWorkflow) promoteRollout(ctx context.Context, tenantID string, exec *contracts.RolloutExecution) error {
	if err := machines.ValidateTransition(exec.Status, contracts.RolloutStatusPromoting); err != nil {
		return err
	}
	if err := w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusPromoting, exec.CurrentStepIndex, 100, "", exec.Version); err != nil {
		return err
	}
	exec.Status = contracts.RolloutStatusPromoting
	exec.Version++

	if err := w.orchestrator.PromoteStableRevision(ctx, tenantID, exec.WorkloadID, exec.TargetImage); err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("promotion failed: %v", err))
	}

	_ = w.traffic.SetTrafficWeight(ctx, tenantID, exec.WorkloadID, 0)
	_ = w.orchestrator.ScaleCanaryReplicas(ctx, tenantID, exec.WorkloadID, 0)

	if err := machines.ValidateTransition(exec.Status, contracts.RolloutStatusCompleted); err != nil {
		return err
	}
	return w.repo.UpdateExecutionStatus(ctx, tenantID, exec.ID, contracts.RolloutStatusCompleted, exec.CurrentStepIndex, 100, "", exec.Version)
}
