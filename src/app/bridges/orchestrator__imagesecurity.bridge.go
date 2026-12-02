/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR <-> IMAGE SECURITY BRIDGE (X-03, I-04, I-06, I-15)

 1. Role:
    - Bridges deployment-orchestrator image admission gate to imagesecurity.ImageSecurityBridgeProvider.
 2. Invariants:
    - Fail-closed when provider is nil, erroring, or kill-switched; zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	imagesecurity "internal-developer-platform/src/features/image-security"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	orchestratorImageSecIntegrationID = "deployment-orchestrator-image-security"
	defaultOrchestratorGateTimeout    = 15 * time.Second
)

type OrchestratorImageSecurityBridge struct {
	provider   imagesecurity.ImageSecurityBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewOrchestratorImageSecurityBridge(provider imagesecurity.ImageSecurityBridgeProvider) *OrchestratorImageSecurityBridge {
	return &OrchestratorImageSecurityBridge{
		provider:   provider,
		hopTimeout: defaultOrchestratorGateTimeout,
	}
}

func (b *OrchestratorImageSecurityBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *OrchestratorImageSecurityBridge) AssessWorkloadImage(ctx context.Context, req deploymentorchestrator.SecurityGateRequest) (deploymentorchestrator.SecurityGateResult, error) {
	start := time.Now()
	out := deploymentorchestrator.SecurityGateResult{Admitted: false, ScanStatus: "BLOCKED", BlockReason: "image-security bridge unavailable"}
	err := observability.WithClientSpan(ctx, "bridge.orchestrator_image_security.assess", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("image-security bridge disabled by runtime kill switch: fail-closed")
		}
		if b.provider == nil {
			return errors.NewDownstreamUnavailableError("image-security bridge provider unavailable: fail-closed")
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
		res, callErr := b.provider.AssessWorkloadImage(callCtx, imagesecurity.AdmissionCheckRequest{
			TenantID:        req.TenantID,
			Namespace:       req.Namespace,
			ImageRepository: req.ImageRepository,
			ImageDigest:     req.ImageDigest,
			Exposure:        req.Exposure,
		})
		out = deploymentorchestrator.SecurityGateResult{
			Admitted:    res.Admitted,
			ScanStatus:  res.ScanStatus,
			BlockReason: res.BlockReason,
		}
		return callErr
	},
		attribute.String("integration.id", orchestratorImageSecIntegrationID),
		attribute.String("tenant.id", req.TenantID),
		attribute.String("image.digest", req.ImageDigest),
	)
	if err != nil {
		observability.RecordIntegrationCall(orchestratorImageSecIntegrationID, "assess_workload_image", "error", "unavailable", time.Since(start))
		return out, err
	}
	observability.RecordIntegrationCall(orchestratorImageSecIntegrationID, "assess_workload_image", "success", "", time.Since(start))
	return out, nil
}
