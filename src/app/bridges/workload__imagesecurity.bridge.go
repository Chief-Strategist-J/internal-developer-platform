/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD <-> IMAGE SECURITY BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Bridges workload image admission checks to imagesecurity.ImageSecurityBridgeProvider via root index imports only.
 2. Invariants:
    - Fail-closed when image-security provider is nil, erroring, or kill-switched (I-06, I-15).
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

	imagesecurity "internal-developer-platform/src/features/image-security"
)

const (
	workloadImageSecIntegrationID  = "workload-image-security-bridge"
	defaultWorkloadImageSecTimeout = 5 * time.Second
)

type WorkloadImageSecurityBridge struct {
	provider   imagesecurity.ImageSecurityBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadImageSecurityBridge(provider imagesecurity.ImageSecurityBridgeProvider) *WorkloadImageSecurityBridge {
	return &WorkloadImageSecurityBridge{
		provider:   provider,
		hopTimeout: defaultWorkloadImageSecTimeout,
	}
}

func (b *WorkloadImageSecurityBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *WorkloadImageSecurityBridge) CheckImageAdmission(ctx context.Context, tenantID, namespace, repo, digest string) (bool, string, error) {
	res, err := b.AssessWorkloadImage(ctx, imagesecurity.AdmissionCheckRequest{
		TenantID:        tenantID,
		Namespace:       namespace,
		ImageRepository: repo,
		ImageDigest:     digest,
	})
	return res.Admitted, res.BlockReason, err
}

func (b *WorkloadImageSecurityBridge) AssessWorkloadImage(ctx context.Context, req imagesecurity.AdmissionCheckRequest) (imagesecurity.AdmissionCheckResult, error) {
	fallback := imagesecurity.AdmissionCheckResult{Admitted: false, ScanStatus: "BLOCKED", BlockReason: "image-security bridge unavailable"}
	spec := bridgeCallSpec{
		spanName: "bridge.workload_image_security.assess", integrationID: workloadImageSecIntegrationID,
		operation: "assess_workload_image", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "image-security",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", req.TenantID), attribute.String("image.digest", req.ImageDigest)},
	}
	return runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (imagesecurity.AdmissionCheckResult, error) {
		return b.provider.AssessWorkloadImage(callCtx, req)
	})
}
