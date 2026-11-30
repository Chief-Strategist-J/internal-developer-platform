/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD <-> PLATFORM REGIME BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Implements kubernetes-workload-provisioning's RegimeGuardBridge using platform-regime's
      RegimeBridgeProvider via root index imports only.
 2. Invariants:
    - Fail-closed when regime provider is nil, erroring, or kill-switched (I-06, I-15).
    - Enforces caller deadline budget / derived hop timeout (I-04).
    - Emits OTel client spans (I-10) and standard integration telemetry (I-120).
    - Zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	platformregime "internal-developer-platform/src/features/platform-regime"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	workloadRegimeBridgeIntegrationID = "kubernetes-workload-provisioning-platform-regime"
	defaultWorkloadRegimeHopTimeout   = 2 * time.Second
)

type WorkloadRegimeBridge struct {
	regime     platformregime.RegimeBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadRegimeBridge(regime platformregime.RegimeBridgeProvider) *WorkloadRegimeBridge {
	return &WorkloadRegimeBridge{
		regime:     regime,
		hopTimeout: defaultWorkloadRegimeHopTimeout,
	}
}

func (b *WorkloadRegimeBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *WorkloadRegimeBridge) EvaluateWorkloadRegime(ctx context.Context, req kubernetesworkloadprovisioning.RegimeEvaluationRequest) (kubernetesworkloadprovisioning.RegimeEvaluationResult, error) {
	start := time.Now()
	out := kubernetesworkloadprovisioning.RegimeEvaluationResult{Allowed: false}
	err := observability.WithClientSpan(ctx, "bridge.workload_regime.evaluate_workload_regime", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("workload regime bridge disabled by runtime kill switch: fail-closed")
		}
		if b.regime == nil {
			return errors.NewDownstreamUnavailableError("regime bridge provider unavailable: fail-closed")
		}
		if err := resilience.ValidateDeadlineBudget(spanCtx, 50*time.Millisecond, 100*time.Millisecond); err != nil {
			return err
		}
		callCtx := spanCtx
		if _, hasDeadline := spanCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			callCtx, cancel = context.WithTimeout(spanCtx, b.hopTimeout)
			defer cancel()
		}
		ok, violations, callErr := b.regime.EvaluateWorkloadCompliance(callCtx, req.TenantID, platformregime.WorkloadComplianceEvalInput{
			Namespace:           req.Namespace,
			AuditRetentionDays:  req.AuditRetentionDays,
			HasEncryptedSecrets: req.HasEncryptedSecrets,
			KMSKeyURI:           req.KMSKeyURI,
		})
		if callErr != nil {
			return callErr
		}
		mapped := make([]kubernetesworkloadprovisioning.RegimeViolation, 0, len(violations))
		for _, v := range violations {
			mapped = append(mapped, kubernetesworkloadprovisioning.RegimeViolation{
				Rule:    v.Rule,
				Message: v.Message,
			})
		}
		out = kubernetesworkloadprovisioning.RegimeEvaluationResult{
			Allowed:    ok,
			Violations: mapped,
		}
		return nil
	},
		attribute.String("integration.id", workloadRegimeBridgeIntegrationID),
		attribute.String("tenant.id", req.TenantID),
		attribute.String("namespace", req.Namespace),
	)
	if err != nil {
		observability.RecordIntegrationCall(workloadRegimeBridgeIntegrationID, "evaluate_workload_regime", "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(workloadRegimeBridgeIntegrationID, "evaluate_workload_regime", "success", "", time.Since(start))
	return out, nil
}
