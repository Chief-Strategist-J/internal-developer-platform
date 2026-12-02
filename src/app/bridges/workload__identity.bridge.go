/*
ALGORITHM & ARCHITECTURE BLUEPRINT: WORKLOAD <-> IDENTITY BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15)

 1. Role:
    - Bridges kubernetes-workload-provisioning WIF resolution checks to identityintegration.IdentityBridgeProvider.
 2. Invariants:
    - Fail-closed when identity provider is nil, erroring, or kill-switched; zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	identityintegration "internal-developer-platform/src/features/identity-integration"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	workloadIdentityIntegrationID  = "workload-identity-bridge"
	defaultWorkloadIdentityTimeout = 5 * time.Second
)

type WorkloadIdentityBridge struct {
	provider   identityintegration.IdentityBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewWorkloadIdentityBridge(provider identityintegration.IdentityBridgeProvider) *WorkloadIdentityBridge {
	return &WorkloadIdentityBridge{
		provider:   provider,
		hopTimeout: defaultWorkloadIdentityTimeout,
	}
}

func (b *WorkloadIdentityBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *WorkloadIdentityBridge) VerifyWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (bool, string, error) {
	start := time.Now()
	bound := false
	detail := "workload identity bridge unavailable"
	err := observability.WithClientSpan(ctx, "bridge.workload_identity.resolve", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("workload identity bridge disabled by runtime kill switch: fail-closed")
		}
		if b.provider == nil {
			return errors.NewDownstreamUnavailableError("workload identity bridge provider unavailable: fail-closed")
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
		res, callErr := b.provider.ResolveWorkloadIdentity(callCtx, identityintegration.WorkloadIdentityRequest{
			TenantID: tenantID,
			AppName:  appName,
			EnvUID:   envUID,
		})
		if callErr != nil {
			return callErr
		}
		if !res.Bound {
			bound = false
			detail = "no workload identity binding registered for app=" + appName
			return nil
		}
		bound = true
		detail = res.K8sSA + " -> " + res.GCPSA
		return nil
	},
		attribute.String("integration.id", workloadIdentityIntegrationID),
		attribute.String("tenant.id", tenantID),
		attribute.String("app.name", appName),
	)
	if err != nil {
		observability.RecordIntegrationCall(workloadIdentityIntegrationID, "resolve_workload_identity", "error", "unavailable", time.Since(start))
		return false, detail, err
	}
	observability.RecordIntegrationCall(workloadIdentityIntegrationID, "resolve_workload_identity", "success", "", time.Since(start))
	return bound, detail, nil
}
