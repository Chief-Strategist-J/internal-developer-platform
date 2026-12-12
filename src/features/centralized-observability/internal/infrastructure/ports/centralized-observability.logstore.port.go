/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY LOG STORE PORT (V.3 role 10)

 1. Role:
    - Read access to stored log records of one tenant, newest first by (timestamp, key).
 2. Invariants:
    - Implementations restrict results to LogQuery.TenantID and to the window [From, To).
    - With LogQuery.After set, only rows strictly after that position are returned; at most LogQuery.Limit rows.
    - Failures are kernel.PortError values carrying exactly one kind.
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
