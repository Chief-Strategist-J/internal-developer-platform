/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only PlatformAuditTrailModule, BuildModule, the Recorder capability, the event source it consumes from and the event value types.
 2. Invariants:
    - Only src/app/ and src/main.go may import this root package (L-01, X-05).
    - Zero inline comments below this header.
*/
package platformaudittrail

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/lifecycle"
)

type (
	AuditEvent     = contracts.AuditEvent
	EventData      = contracts.EventData
	Actor          = contracts.Actor
	Action         = contracts.Action
	TargetResource = contracts.TargetResource
	Outcome        = contracts.Outcome
	Tier           = contracts.Tier
	InboundEvent   = contracts.InboundEvent
	EventSource    = lifecycle.EventSource
)

type Recorder interface {
	Record(ctx context.Context, tx *sql.Tx, ev AuditEvent) error
}
