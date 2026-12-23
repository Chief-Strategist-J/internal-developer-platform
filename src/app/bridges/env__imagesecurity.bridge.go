/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT <-> IMAGE SECURITY BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Bridges promotion digest attestation and vulnerability verification to imagesecurity.ImageSecurityBridgeProvider.
 2. Invariants:
    - Fail-closed when image-security provider is nil, erroring, or kill-switched (I-06, I-15).
    - Enforces caller deadline budget / derived hop timeout (I-04).
    - Emits OTel client spans (I-10) and standard integration telemetry (I-120).
    - Zero inline comments below header; <= 30 lines per function.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	environmentmanagement "internal-developer-platform/src/features/environment-management"
	imagesecurity "internal-developer-platform/src/features/image-security"
)

const (
	envImageSecIntegrationID  = "environment-management-image-security"
	defaultEnvImageSecTimeout = 3 * time.Second
)

type EnvImageSecurityBridge struct {
	provider   imagesecurity.ImageSecurityBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewEnvImageSecurityBridge(provider imagesecurity.ImageSecurityBridgeProvider) *EnvImageSecurityBridge {
	return &EnvImageSecurityBridge{
		provider:   provider,
		hopTimeout: defaultEnvImageSecTimeout,
	}
}

func (b *EnvImageSecurityBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *EnvImageSecurityBridge) VerifyArtifactForPromotion(ctx context.Context, tenantID, digest, targetClass string) (bool, string, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.env_image_security.verify_promotion", integrationID: envImageSecIntegrationID,
		operation: "verify_promotion_digest", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "image-security",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("image.digest", digest)},
	}
	res, err := runBridgeCall(ctx, spec, imagesecurity.AdmissionCheckResult{}, func(callCtx context.Context) (imagesecurity.AdmissionCheckResult, error) {
		return b.provider.AssessWorkloadImage(callCtx, imagesecurity.AdmissionCheckRequest{
			TenantID: tenantID, Namespace: targetClass, ImageDigest: digest, Exposure: targetClass,
		})
	})
	if err != nil {
		return false, res.BlockReason, err
	}
	return res.Admitted, res.BlockReason, nil
}

var _ environmentmanagement.ArtifactAttestationBridge = (*EnvImageSecurityBridge)(nil)
