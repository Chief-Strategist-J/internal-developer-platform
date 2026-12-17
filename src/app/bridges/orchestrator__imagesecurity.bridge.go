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
	fallback := deploymentorchestrator.SecurityGateResult{Admitted: false, ScanStatus: "BLOCKED", BlockReason: "image-security bridge unavailable"}
	spec := bridgeCallSpec{
		spanName: "bridge.orchestrator_image_security.assess", integrationID: orchestratorImageSecIntegrationID,
		operation: "assess_workload_image", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "image-security",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", req.TenantID), attribute.String("image.digest", req.ImageDigest)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (deploymentorchestrator.SecurityGateResult, error) {
		res, callErr := b.provider.AssessWorkloadImage(callCtx, imagesecurity.AdmissionCheckRequest{
			TenantID: req.TenantID, Namespace: req.Namespace, ImageRepository: req.ImageRepository,
			ImageDigest: req.ImageDigest, Exposure: req.Exposure,
		})
		return deploymentorchestrator.SecurityGateResult{
			Admitted: res.Admitted, ScanStatus: res.ScanStatus, BlockReason: res.BlockReason,
			Violations: res.Violations, Findings: securityGateFindings(res.Findings),
		}, callErr
	})
}

func securityGateFindings(in []imagesecurity.AdmissionFinding) []deploymentorchestrator.SecurityGateFinding {
	out := make([]deploymentorchestrator.SecurityGateFinding, 0, len(in))
	for _, f := range in {
		out = append(out, deploymentorchestrator.SecurityGateFinding{ID: f.ID, Package: f.Package, InstalledVersion: f.InstalledVersion, FixedVersion: f.FixedVersion, Severity: f.Severity, HasFix: f.HasFix})
	}
	return out
}
