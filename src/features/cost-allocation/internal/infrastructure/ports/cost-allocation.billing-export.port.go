/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION BILLING EXPORT PORT (V.3 role 10, I-03, I-40)

1. Purpose:
   - Outbound contract named for OUR capability: read the billing line items of one invoice month and the days
     on which the export has no rows. The vendor (Cloud Billing export in BigQuery) is behind an adapter only.
2. Invariants:
   - Vendor SDK types, SQL and pagination never cross this port (I-03).
   - No adapter exists until integrations.yml entry cost-allocation-gcp-billing-export is active; the module fails closed.
   - Zero inline comments below this header.
*/

package ports

import (
	"context"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
)

type BillingExportPort interface {
	FetchSnapshot(ctx context.Context, invoiceMonth string) (contracts.BillingSnapshot, error)
}
