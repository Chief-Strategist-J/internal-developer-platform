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
	type wifOutcome struct {
		bound  bool
		detail string
	}
	spec := bridgeCallSpec{
		spanName: "bridge.workload_identity.resolve", integrationID: workloadIdentityIntegrationID,
		operation: "resolve_workload_identity", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.provider == nil, providerName: "workload identity",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("app.name", appName)},
	}
	fallback := wifOutcome{bound: false, detail: "workload identity bridge unavailable"}
	res, err := runBridgeCall(ctx, spec, fallback, func(callCtx context.Context) (wifOutcome, error) {
		r, callErr := b.provider.ResolveWorkloadIdentity(callCtx, identityintegration.WorkloadIdentityRequest{
			TenantID: tenantID, AppName: appName, EnvUID: envUID,
		})
		if callErr != nil {
			return fallback, callErr
		}
		if !r.Bound {
			return wifOutcome{bound: false, detail: "no workload identity binding registered for app=" + appName}, nil
		}
		return wifOutcome{bound: true, detail: r.K8sSA + " -> " + r.GCPSA}, nil
	})
	return res.bound, res.detail, err
}
