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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/shared/errors"
)

const (
	canaryDrainRPSFormat = `sum(irate(istio_requests_total{destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary"}[1m]))`
	errorRateFormat      = `(sum(rate(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary",response_code=~"5.."}[1m])) or vector(0)) / (sum(rate(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary"}[1m])) > 0) * 100`
	canaryRequestsFormat = `sum(increase(istio_requests_total{reporter="destination",destination_workload_namespace=%[1]q,destination_canonical_service=%[2]q,destination_version="canary"}[1m])) or vector(0)`
)

func CanaryDrainQuery(exec *contracts.RolloutExecution) (string, error) {
	return scopedQuery(canaryDrainRPSFormat, exec)
}

func ErrorRateQuery(exec *contracts.RolloutExecution) (string, error) {
	return scopedQuery(errorRateFormat, exec)
}

func CanaryRequestsQuery(exec *contracts.RolloutExecution) (string, error) {
	return scopedQuery(canaryRequestsFormat, exec)
}

func scopedQuery(format string, exec *contracts.RolloutExecution) (string, error) {
	if exec.Scope() == "" || exec.WorkloadID == "" {
		return "", errors.NewInternalError("rollout has no namespace or workload to scope its metric query")
	}
	return fmt.Sprintf(format, exec.Scope(), exec.WorkloadID), nil
}

type Observer interface {
	Step(ctx context.Context, step string, fn func(context.Context) error) error
	Rule(ctx context.Context, table string, fn func() error) error
	Transition(ctx context.Context, from, to contracts.RolloutStatus) error
	Recovered(ctx context.Context, kind string, err error)
}

type CanaryRolloutWorkflow struct {
	observer     Observer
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
	observer Observer,
) *CanaryRolloutWorkflow {
	return &CanaryRolloutWorkflow{
		observer:     observer,
		traffic:      traffic,
		orchestrator: orchestrator,
		analysis:     analysis,
		repo:         repo,
		drGuard:      drGuard,
	}
}

func (w *CanaryRolloutWorkflow) SetPolicy(policy contracts.CanaryPolicyConfig) {
	w.policy = policy
}

func (w *CanaryRolloutWorkflow) ExecuteStepProgression(ctx context.Context, tenantID, executionID string, now time.Time) error {
	var exec *contracts.RolloutExecution
	var plan *contracts.RolloutPlan
	err := w.observer.Step(ctx, "load_and_fence", func(ctx context.Context) (stepErr error) {
		exec, plan, stepErr = w.loadAndFenceCheck(ctx, tenantID, executionID)
		return stepErr
	})
	if err != nil {
		return err
	}
	if exec.CurrentStepIndex >= len(plan.Steps) {
		return w.observer.Step(ctx, "promote", func(ctx context.Context) error { return w.promoteRollout(ctx, tenantID, exec) })
	}
	currentStep := plan.Steps[exec.CurrentStepIndex]
	justRouted := exec.CurrentWeightPct != currentStep.WeightPct
	if err := w.observer.Step(ctx, "route_traffic", func(ctx context.Context) error {
		return w.routeCanaryTraffic(ctx, tenantID, exec, currentStep.WeightPct)
	}); err != nil {
		return err
	}
	if justRouted && currentStep.PauseDuration > 0 {
		return w.observer.Step(ctx, "pause", func(ctx context.Context) error { return w.markAnalyzing(ctx, exec, currentStep.WeightPct) })
	}
	held := false
	if err := w.observer.Step(ctx, "analyze", func(ctx context.Context) (stepErr error) {
		held, stepErr = w.evaluateStepMetrics(ctx, tenantID, exec, plan, now)
		return stepErr
	}); err != nil || held {
		return err
	}
	nextIndex := exec.CurrentStepIndex + 1
	if nextIndex >= len(plan.Steps) {
		return w.observer.Step(ctx, "promote", func(ctx context.Context) error { return w.promoteRollout(ctx, tenantID, exec) })
	}
	return w.updateStatus(ctx, exec, contracts.RolloutStatusRoutingStep, nextIndex, currentStep.WeightPct)
}

func (w *CanaryRolloutWorkflow) loadAndFenceCheck(ctx context.Context, tenantID, executionID string) (*contracts.RolloutExecution, *contracts.RolloutPlan, error) {
	exec, err := w.repo.GetExecution(ctx, tenantID, executionID)
	if err != nil {
		return nil, nil, err
	}
	plan, err := w.repo.GetPlan(ctx, tenantID, exec.PlanID)
	if err != nil {
		return nil, nil, err
	}
	if w.drGuard == nil {
		return nil, nil, w.abortRollout(ctx, tenantID, exec, "disaster recovery fencing guard unavailable: fail-closed")
	}
	fenced, fenceErr := w.drGuard.IsWorkloadFenced(ctx, tenantID, exec.WorkloadID)
	if fenceErr != nil {
		return nil, nil, w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("disaster recovery fencing check failed closed: %v", fenceErr), fenceErr)
	}
	if fenced {
		return nil, nil, w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("disaster recovery fencing active for workload %s", exec.WorkloadID))
	}
	return exec, plan, nil
}

func (w *CanaryRolloutWorkflow) routeCanaryTraffic(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, weightPct int) error {
	if err := w.observer.Transition(ctx, exec.Status, contracts.RolloutStatusRoutingStep); err != nil {
		return err
	}
	if err := w.updateStatus(ctx, exec, contracts.RolloutStatusRoutingStep, exec.CurrentStepIndex, exec.CurrentWeightPct); err != nil {
		return err
	}
	exec.Status = contracts.RolloutStatusRoutingStep
	exec.Version++

	health, err := w.orchestrator.GetCanaryHealth(ctx, exec.Scope(), exec.WorkloadID)
	if err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("failed to get pod health: %v", err), err)
	}
	if err := w.observer.Rule(ctx, "canary_readiness", func() error { return rules.ValidateCanaryReadiness(health) }); err != nil {
		return w.abortRollout(ctx, tenantID, exec, err.Error(), err)
	}
	if err := w.traffic.SetTrafficWeight(ctx, exec.Scope(), exec.WorkloadID, weightPct); err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("failed to shift traffic weight: %v", err), err)
	}
	return nil
}

type analysisEval struct {
	query   string
	samples []float64
	now     time.Time
}

func (w *CanaryRolloutWorkflow) evaluateStepMetrics(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, plan *contracts.RolloutPlan, now time.Time) (bool, error) {
	if err := w.markAnalyzing(ctx, exec, plan.Steps[exec.CurrentStepIndex].WeightPct); err != nil {
		return false, err
	}
	countQuery, err := CanaryRequestsQuery(exec)
	if err != nil {
		return false, w.abortRollout(ctx, tenantID, exec, err.Error(), err)
	}
	counts, err := w.analysis.QueryMetricSamples(ctx, tenantID, exec.WorkloadID, countQuery, contracts.AnalysisWindow)
	if err != nil {
		return false, w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("metric query failed: %v", err), err)
	}
	requests := latestSample(counts)
	required := rules.RequiredCanaryRequests(plan.MinSamples, plan.FailureThreshold)
	if requests < required {
		breached, err := w.alreadyBreached(ctx, exec, plan.FailureThreshold, requests, required)
		if err != nil {
			return false, w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("metric query failed: %v", err), err)
		}
		if !breached {
			return true, w.recordAnalysis(ctx, exec, contracts.RolloutAnalysisRun{
				MetricName: "canary_requests", Query: countQuery, MeasuredValue: requests,
				ThresholdValue: required, Verdict: contracts.AnalysisVerdictInconclusive,
			}, now)
		}
	}
	return w.judgeErrorRate(ctx, exec, plan, now)
}

func (w *CanaryRolloutWorkflow) alreadyBreached(ctx context.Context, exec *contracts.RolloutExecution, thresholdPct, requests, required float64) (bool, error) {
	query, err := ErrorRateQuery(exec)
	if err != nil {
		return false, err
	}
	samples, err := w.analysis.QueryMetricSamples(ctx, exec.TenantID, exec.WorkloadID, query, contracts.AnalysisWindow)
	return rules.BreachesFullSample(requests, latestSample(samples), thresholdPct, required), err
}

func (w *CanaryRolloutWorkflow) markAnalyzing(ctx context.Context, exec *contracts.RolloutExecution, weightPct int) error {
	if err := w.observer.Transition(ctx, exec.Status, contracts.RolloutStatusAnalyzing); err != nil {
		return err
	}
	if err := w.updateStatus(ctx, exec, contracts.RolloutStatusAnalyzing, exec.CurrentStepIndex, weightPct); err != nil {
		return err
	}
	exec.Status = contracts.RolloutStatusAnalyzing
	exec.CurrentWeightPct = weightPct
	exec.Version++
	return nil
}

func latestSample(samples []float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	return samples[len(samples)-1]
}

func (w *CanaryRolloutWorkflow) judgeErrorRate(ctx context.Context, exec *contracts.RolloutExecution, plan *contracts.RolloutPlan, now time.Time) (bool, error) {
	query, err := ErrorRateQuery(exec)
	if err != nil {
		return false, w.abortRollout(ctx, exec.TenantID, exec, err.Error(), err)
	}
	samples, err := w.analysis.QueryMetricSamples(ctx, exec.TenantID, exec.WorkloadID, query, contracts.AnalysisWindow)
	if err != nil {
		return false, w.abortRollout(ctx, exec.TenantID, exec, fmt.Sprintf("metric query failed: %v", err), err)
	}
	var verdict contracts.AnalysisVerdict
	var measured float64
	evalErr := w.observer.Rule(ctx, "metric_threshold", func() (ruleErr error) {
		verdict, measured, ruleErr = rules.EvaluateMetricThreshold(samples, plan.FailureThreshold, 1)
		return ruleErr
	})
	if err := w.recordAnalysis(ctx, exec, contracts.RolloutAnalysisRun{
		MetricName: "error_rate", Query: query, MeasuredValue: measured, ThresholdValue: plan.FailureThreshold, Verdict: verdict,
	}, now); err != nil {
		return false, w.abortRollout(ctx, exec.TenantID, exec, fmt.Sprintf("analysis record failed: %v", err), err)
	}
	if verdict == contracts.AnalysisVerdictFail {
		return false, w.abortRollout(ctx, exec.TenantID, exec, fmt.Sprintf("metric analysis failure: measured %.2f%% exceeds threshold %.2f%%", measured, plan.FailureThreshold))
	}
	return evalErr != nil, nil
}

func (w *CanaryRolloutWorkflow) recordAnalysis(ctx context.Context, exec *contracts.RolloutExecution, run contracts.RolloutAnalysisRun, now time.Time) error {
	if run.Verdict == "" {
		run.Verdict = contracts.AnalysisVerdictPass
	}
	ts := now.UTC()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", exec.ID, exec.Version, ts.UnixNano())))
	hexID := hex.EncodeToString(sum[:13])
	run.ID = "danly_" + hexID
	run.PublicID = "danly_" + hexID
	run.TenantID = exec.TenantID
	run.ExecutionID = exec.ID
	run.CorrelationID = exec.CorrelationID
	run.CreatedAt = ts
	return w.repo.RecordAnalysisRun(ctx, run)
}

func (w *CanaryRolloutWorkflow) updateStatus(ctx context.Context, exec *contracts.RolloutExecution, status contracts.RolloutStatus, stepIdx int, weightPct int) error {
	return w.repo.UpdateExecutionStatus(ctx, contracts.ExecutionStatusUpdate{
		TenantID:        exec.TenantID,
		ExecutionID:     exec.ID,
		Status:          status,
		StepIndex:       stepIdx,
		WeightPct:       weightPct,
		ExpectedVersion: exec.Version,
	})
}

func (w *CanaryRolloutWorkflow) abortRollout(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, reason string, cause ...error) error {
	return w.observer.Step(ctx, "abort", func(ctx context.Context) error {
		return w.compensate(ctx, tenantID, exec, reason, cause...)
	})
}

func (w *CanaryRolloutWorkflow) compensate(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, reason string, cause ...error) error {
	if err := w.teardown(ctx, tenantID, exec, reason); err != nil {
		return withCauses(err, cause...)
	}
	return withCauses(errors.NewInternalError(fmt.Sprintf("rollout aborted: %s", reason)), cause...)
}

func (w *CanaryRolloutWorkflow) teardown(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, reason string) error {
	if exec.Status != contracts.RolloutStatusInitializing {
		if err := w.awaitCanaryDrain(ctx, tenantID, exec, reason); err != nil {
			return err
		}
	}
	if err := w.traffic.SetTrafficWeight(ctx, exec.Scope(), exec.WorkloadID, 0); err != nil {
		return err
	}
	if err := w.orchestrator.ScaleCanaryReplicas(ctx, exec.Scope(), exec.WorkloadID, 0); err != nil {
		w.observer.Recovered(ctx, "scale_canary_down", err)
	}
	if saveErr := w.repo.UpdateExecutionStatus(ctx, contracts.ExecutionStatusUpdate{
		TenantID: tenantID, ExecutionID: exec.ID, Status: contracts.RolloutStatusAborted,
		StepIndex: exec.CurrentStepIndex, WeightPct: 0, ErrorMsg: reason, ExpectedVersion: exec.Version,
	}); saveErr != nil {
		return withCauses(errors.NewInternalError(fmt.Sprintf("rollout aborted (%s) and status save failed", reason), saveErr), saveErr)
	}
	return nil
}

func withCauses(err error, cause ...error) error {
	for _, c := range cause {
		err = fmt.Errorf("%w: %w", err, c)
	}
	return err
}

func (w *CanaryRolloutWorkflow) awaitCanaryDrain(ctx context.Context, tenantID string, exec *contracts.RolloutExecution, reason string) error {
	if err := w.traffic.SetTrafficWeight(ctx, exec.Scope(), exec.WorkloadID, 0); err != nil {
		w.observer.Recovered(ctx, "zero_traffic", err)
	}
	if err := waitWithContext(ctx, w.policy.AbortDrain); err != nil {
		if err := w.repo.UpdateExecutionStatus(context.WithoutCancel(ctx), contracts.ExecutionStatusUpdate{
			TenantID: tenantID, ExecutionID: exec.ID, Status: contracts.RolloutStatusAborting,
			StepIndex: exec.CurrentStepIndex, WeightPct: 0, ErrorMsg: reason + " (drain interrupted)", ExpectedVersion: exec.Version,
		}); err != nil {
			w.observer.Recovered(ctx, "persist_aborting", err)
		}
		return errors.NewInternalError(fmt.Sprintf("rollout abort drain interrupted: %s", reason))
	}
	if !w.waitForZeroCanaryRPS(ctx, tenantID, exec) {
		drainMsg := fmt.Sprintf("%s (P0-03 drain timeout: active canary RPS > 0)", reason)
		if err := w.repo.UpdateExecutionStatus(context.WithoutCancel(ctx), contracts.ExecutionStatusUpdate{
			TenantID: tenantID, ExecutionID: exec.ID, Status: contracts.RolloutStatusAborting,
			StepIndex: exec.CurrentStepIndex, WeightPct: 0, ErrorMsg: drainMsg, ExpectedVersion: exec.Version,
		}); err != nil {
			w.observer.Recovered(ctx, "persist_aborting", err)
		}
		return errors.NewConflictError(fmt.Sprintf("rollout abort held before pod teardown: %s", drainMsg))
	}
	return nil
}

func (w *CanaryRolloutWorkflow) waitForZeroCanaryRPS(ctx context.Context, tenantID string, exec *contracts.RolloutExecution) bool {
	drainQuery, err := CanaryDrainQuery(exec)
	if err != nil {
		w.observer.Recovered(ctx, "drain_scope", err)
		return false
	}
	if w.policy.AbortMax <= 0 {
		samples, err := w.analysis.QueryMetricSamples(ctx, tenantID, exec.WorkloadID, drainQuery, contracts.AnalysisWindow)
		return err == nil && IsZeroRPS(samples)
	}
	pollInterval := 25 * time.Millisecond
	if w.policy.AbortMax > 2*time.Second {
		pollInterval = 500 * time.Millisecond
	}
	deadlineCtx, cancel := context.WithTimeout(ctx, w.policy.AbortMax)
	defer cancel()
	for {
		samples, err := w.analysis.QueryMetricSamples(deadlineCtx, tenantID, exec.WorkloadID, drainQuery, contracts.AnalysisWindow)
		if err == nil && IsZeroRPS(samples) {
			return true
		}
		if waitErr := waitWithContext(deadlineCtx, pollInterval); waitErr != nil {
			return false
		}
	}
}

// IsZeroRPS judges the newest sample; missing or non-numeric data never allows a teardown.
func IsZeroRPS(samples []float64) bool {
	return len(samples) > 0 && samples[len(samples)-1] == 0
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
	if err := w.observer.Transition(ctx, exec.Status, contracts.RolloutStatusPromoting); err != nil {
		return err
	}
	if err := w.updateStatus(ctx, exec, contracts.RolloutStatusPromoting, exec.CurrentStepIndex, 100); err != nil {
		return err
	}
	exec.Status = contracts.RolloutStatusPromoting
	exec.Version++

	if err := w.orchestrator.PromoteStableRevision(ctx, exec.Scope(), exec.WorkloadID, exec.TargetImage); err != nil {
		return w.abortRollout(ctx, tenantID, exec, fmt.Sprintf("promotion failed: %v", err), err)
	}

	if err := w.traffic.SetTrafficWeight(ctx, exec.Scope(), exec.WorkloadID, 0); err != nil {
		w.observer.Recovered(ctx, "zero_traffic", err)
	}
	if err := w.orchestrator.ScaleCanaryReplicas(ctx, exec.Scope(), exec.WorkloadID, 0); err != nil {
		w.observer.Recovered(ctx, "scale_canary_down", err)
	}

	if err := w.observer.Transition(ctx, exec.Status, contracts.RolloutStatusCompleted); err != nil {
		return err
	}
	return w.updateStatus(ctx, exec, contracts.RolloutStatusCompleted, exec.CurrentStepIndex, 100)
}
