/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE FAKE PRICING ADAPTER (V.3 role 11, Invariant A)

1. Purpose:
   - FAKE PricingPort double with an injectable price and failure for gate tests; never selected in production.
2. Invariants:
   - Returns the configured fixed price for every size class unless Err is set.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
)

type FakePricingAdapter struct {
	Price float64
	Err   error
}

func NewFakePricingAdapter(price float64) *FakePricingAdapter {
	return &FakePricingAdapter{Price: price}
}

func (a *FakePricingAdapter) Monthly(_ context.Context, _ contracts.Module, _, _ string) (float64, error) {
	return a.Price, a.Err
}
