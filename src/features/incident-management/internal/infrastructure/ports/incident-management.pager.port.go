/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT PAGER PORT (V.3 role 10, I-05)

 1. Role:
    - Pages one on-call target.
 2. Invariants:
    - Page.DedupKey is stable across retries so the provider collapses duplicates.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

type Pager interface {
	Page(ctx context.Context, target contracts.Target, page contracts.Page) error
}
