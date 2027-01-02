/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TRACE STORE PORT (V.3 role 10)

 1. Role:
    - Fetches every stored span of one trace.
 2. Invariants:
    - Returns ErrNotFound for an unknown trace. Tenant filtering is the caller's rule, so every span carries its tenant.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type TraceStore interface {
	FetchSpans(ctx context.Context, tenantID, traceID string) ([]contracts.Span, error)
}
