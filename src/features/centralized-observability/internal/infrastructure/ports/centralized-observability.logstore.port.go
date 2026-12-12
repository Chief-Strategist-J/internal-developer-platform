/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY LOG STORE PORT (V.3 role 10)

 1. Role:
    - Read access to stored log records, newest first.
 2. Invariants:
    - Implementations must restrict results to LogQuery.TenantID.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type LogStore interface {
	SearchLogs(ctx context.Context, q contracts.LogQuery) ([]contracts.LogRecord, error)
}
