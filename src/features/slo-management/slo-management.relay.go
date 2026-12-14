/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO-MANAGEMENT OUTBOX RELAY WIRING (I-85)

 1. Role:
    - Hands this feature's outbox statements to the shared relay; no broker means events stay queued.
 2. Invariants:
    - Zero inline comments below this header.
*/
package slomanagement

import (
	"database/sql"

	"internal-developer-platform/src/features/slo-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/shared/kernel"
)

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "slo-management", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark,
	})}
}
