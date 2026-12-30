/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT <-> COST ALLOCATION BRIDGE (X-03, GO-INT-001, Q-08)

 1. Role:
    - Implements environmentmanagement.TenantBillingBridge using costallocation.CostBridgeProvider
    via root index imports only so environment-management resolves per-tenant GCP billing accounts
    without cross-feature internal imports.
 2. Invariants:
    - Fail-closed when CostAllocation provider is nil, erroring, or kill-switched.
    - Enforces caller deadline budget / derived hop timeout (I-04) and emits OTel + metrics (I-10, I-120).
    - Zero inline comments below header.
*/
package bridges

import (
	"context"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	costallocation "internal-developer-platform/src/features/cost-allocation"
	environmentmanagement "internal-developer-platform/src/features/environment-management"
)

const (
	envCostBridgeIntegrationID = "environment-management-cost-billing-bridge"
	defaultEnvCostHopTimeout   = 2 * time.Second
)

type EnvCostBridge struct {
	cost       costallocation.CostBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewEnvCostBridge(cost costallocation.CostBridgeProvider) *EnvCostBridge {
	return &EnvCostBridge{cost: cost, hopTimeout: defaultEnvCostHopTimeout}
}

func (b *EnvCostBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *EnvCostBridge) ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error) {
	spec := bridgeCallSpec{
		spanName: "bridge.env_cost.resolve_tenant_billing", integrationID: envCostBridgeIntegrationID,
		operation: "resolve_tenant_billing_account", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.cost == nil, providerName: "cost billing",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	return runBridgeCall(ctx, spec, "", func(callCtx context.Context) (string, error) {
		return b.cost.ResolveTenantBillingAccount(callCtx, tenantID)
	})
}

func (b *EnvCostBridge) UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error {
	spec := bridgeCallSpec{
		spanName: "bridge.env_cost.upsert_tenant_billing", integrationID: envCostBridgeIntegrationID,
		operation: "upsert_tenant_billing_account", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.cost == nil, providerName: "cost billing",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID)},
	}
	_, err := runBridgeCall(ctx, spec, "", func(callCtx context.Context) (string, error) {
		return "", b.cost.UpsertTenantBillingAccount(callCtx, tenantID, billingAccountID)
	})
	return err
}

var _ environmentmanagement.TenantBillingBridge = (*EnvCostBridge)(nil)
