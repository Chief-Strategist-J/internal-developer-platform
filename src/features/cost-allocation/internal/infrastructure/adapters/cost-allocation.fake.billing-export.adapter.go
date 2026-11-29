/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION FAKE BILLING EXPORT ADAPTER (V.3 role 11, Invariant A, I-111)

1. Purpose:
   - Fake BillingExportPort for tests: serves seeded snapshots, reports a not-found month as a port error and
     can model an export gap by seeding gap days. It is not a canned-success mock: it fails like the real one.
2. Invariants:
   - Never makes a network call; safe for concurrent use.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"sync"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/shared/kernel"
)

type FakeBillingExportAdapter struct {
	mu        sync.Mutex
	snapshots map[string]contracts.BillingSnapshot
}

func NewFakeBillingExportAdapter() *FakeBillingExportAdapter {
	return &FakeBillingExportAdapter{snapshots: map[string]contracts.BillingSnapshot{}}
}

func (a *FakeBillingExportAdapter) Seed(snapshot contracts.BillingSnapshot) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.snapshots[snapshot.InvoiceMonth] = snapshot
}

func (a *FakeBillingExportAdapter) FetchSnapshot(ctx context.Context, invoiceMonth string) (contracts.BillingSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return contracts.BillingSnapshot{}, &kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: "context done", Cause: err, Retryable: true}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	snapshot, ok := a.snapshots[invoiceMonth]
	if !ok {
		return contracts.BillingSnapshot{}, &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "no export rows for invoice month"}
	}
	return snapshot, nil
}
