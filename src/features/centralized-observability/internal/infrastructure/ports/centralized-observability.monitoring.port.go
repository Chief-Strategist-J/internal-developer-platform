/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING PORTS (V.3 role 08)

 1. Role:
    - MonitoringUpstream is one call to a tenant's saved source; AlertAckStore keeps acknowledgements Alertmanager cannot hold.
 2. Invariants:
    - request.Path comes from this feature only; failures are kernel.PortError or application errors.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type MonitoringUpstream interface {
	Call(ctx context.Context, tenantID string, endpoint contracts.SourceEndpoint, request contracts.SourceRequest) (contracts.SourceResponse, error)
}

type AlertAckStore interface {
	ListAcknowledgements(ctx context.Context, tenantID string) ([]contracts.AlertAcknowledgement, error)
	SaveAcknowledgement(ctx context.Context, tenantID string, ack contracts.AlertAcknowledgement) error
}
