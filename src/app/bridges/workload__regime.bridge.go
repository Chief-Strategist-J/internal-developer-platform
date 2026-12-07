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
	spec := bridgeCallSpec{
		spanName: "bridge.workload_regime.evaluate_workload_regime", integrationID: workloadRegimeBridgeIntegrationID,
		operation: "evaluate_workload_regime", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.regime == nil, providerName: "regime",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", req.TenantID), attribute.String("namespace", req.Namespace)},
	}
	return runBridgeCall(ctx, spec, kubernetesworkloadprovisioning.RegimeEvaluationResult{Allowed: false}, func(callCtx context.Context) (kubernetesworkloadprovisioning.RegimeEvaluationResult, error) {
		ok, violations, callErr := b.regime.EvaluateWorkloadCompliance(callCtx, req.TenantID, platformregime.WorkloadComplianceEvalInput{
			Namespace: req.Namespace, AuditRetentionDays: req.AuditRetentionDays,
			HasEncryptedSecrets: req.HasEncryptedSecrets, KMSKeyURI: req.KMSKeyURI,
		})
		if callErr != nil {
			return kubernetesworkloadprovisioning.RegimeEvaluationResult{Allowed: false}, callErr
		}
		mapped := make([]kubernetesworkloadprovisioning.RegimeViolation, 0, len(violations))
		for _, v := range violations {
			mapped = append(mapped, kubernetesworkloadprovisioning.RegimeViolation{Rule: v.Rule, Message: v.Message})
		}
		return kubernetesworkloadprovisioning.RegimeEvaluationResult{Allowed: ok, Violations: mapped}, nil
	})
}
