/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE CATALOG PRICING ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - REAL PricingPort backed by the platform price table in the registry (indicative monthly price per size class and cloud). Cloud pricing APIs (AWS Price List, Cloud Billing Catalog) are NOT implemented; this adapter is the registry-table source.
2. Invariants:
   - An unknown module, cloud or size class is a typed not-found, never a zero price (IAC-09 fails closed).
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/domain/rules"
	"internal-developer-platform/src/shared/kernel"
)

type CatalogPricingAdapter struct{}

func NewCatalogPricingAdapter() *CatalogPricingAdapter {
	return &CatalogPricingAdapter{}
}

func (a *CatalogPricingAdapter) Monthly(_ context.Context, m contracts.Module, cloud, size string) (float64, error) {
	price, ok := rules.SizePrice(m, size, cloud)
	if !ok {
		return 0, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "no price registered for size class"}
	}
	return price, nil
}
