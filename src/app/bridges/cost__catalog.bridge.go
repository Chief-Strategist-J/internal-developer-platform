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
	spec := bridgeCallSpec{
		spanName: "bridge.cost_catalog.validate_service_owner", integrationID: costCatalogBridgeIntegrationID,
		operation: "validate_service_owner", hopTimeout: b.hopTimeout, disabled: &b.disabled,
		providerNil: b.catalog == nil, providerName: "service catalog",
		attrs: []attribute.KeyValue{attribute.String("tenant.id", tenantID), attribute.String("service.id", serviceID)},
	}
	return runBridgeCall(ctx, spec, costallocation.CatalogServiceLabel{}, func(callCtx context.Context) (costallocation.CatalogServiceLabel, error) {
		summary, callErr := b.catalog.GetServiceOwner(callCtx, tenantID, serviceID)
		if callErr != nil {
			return costallocation.CatalogServiceLabel{}, callErr
		}
		return costallocation.CatalogServiceLabel{ID: summary.ID, Name: summary.Name, Owner: summary.Owner, Status: summary.Status}, nil
	})
}

var _ costallocation.CatalogLabelBridge = (*CostCatalogBridge)(nil)
