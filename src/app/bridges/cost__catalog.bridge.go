/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION <-> SERVICE CATALOG BRIDGE (X-03, GO-INT-001, I-04, I-06, I-15, I-120)

 1. Role:
    - Implements costallocation.CatalogLabelBridge using servicecatalog.CatalogBridgeProvider via root index imports only.
 2. Invariants:
    - Fail-closed when catalog provider is nil, erroring, or kill-switched (I-06, I-15).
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

	costallocation "internal-developer-platform/src/features/cost-allocation"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	costCatalogBridgeIntegrationID = "cost-allocation-service-catalog-labels"
	defaultCostCatalogHopTimeout   = 2 * time.Second
)

type CostCatalogBridge struct {
	catalog    servicecatalog.CatalogBridgeProvider
	hopTimeout time.Duration
	disabled   atomic.Bool
}

func NewCostCatalogBridge(catalog servicecatalog.CatalogBridgeProvider) *CostCatalogBridge {
	return &CostCatalogBridge{
		catalog:    catalog,
		hopTimeout: defaultCostCatalogHopTimeout,
	}
}

func (b *CostCatalogBridge) SetDisabled(disabled bool) {
	b.disabled.Store(disabled)
}

func (b *CostCatalogBridge) ValidateServiceOwner(ctx context.Context, tenantID string, serviceID string) (costallocation.CatalogServiceLabel, error) {
	start := time.Now()
	var out costallocation.CatalogServiceLabel
	err := observability.WithClientSpan(ctx, "bridge.cost_catalog.validate_service_owner", func(spanCtx context.Context) error {
		if b.disabled.Load() {
			return errors.NewDownstreamUnavailableError("cost catalog bridge disabled by runtime kill switch: fail-closed")
		}
		if b.catalog == nil {
			return errors.NewDownstreamUnavailableError("service catalog bridge provider unavailable: fail-closed")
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
		summary, callErr := b.catalog.GetServiceOwner(callCtx, tenantID, serviceID)
		if callErr != nil {
			return callErr
		}
		out = costallocation.CatalogServiceLabel{
			ID:     summary.ID,
			Name:   summary.Name,
			Owner:  summary.Owner,
			Status: summary.Status,
		}
		return nil
	},
		attribute.String("integration.id", costCatalogBridgeIntegrationID),
		attribute.String("tenant.id", tenantID),
		attribute.String("service.id", serviceID),
	)
	if err != nil {
		observability.RecordIntegrationCall(costCatalogBridgeIntegrationID, "validate_service_owner", "error", "unavailable", time.Since(start))
		return costallocation.CatalogServiceLabel{}, err
	}
	observability.RecordIntegrationCall(costCatalogBridgeIntegrationID, "validate_service_owner", "success", "", time.Since(start))
	return out, nil
}

var _ costallocation.CatalogLabelBridge = (*CostCatalogBridge)(nil)
