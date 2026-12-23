/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT APP LOOKUP PORTS (V.3 role 08)

 1. Role:
    - Cross-feature app lookup port and service-scoped incident store interface.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

type IncidentAppLookupPort interface {
	GetAppName(ctx context.Context, tenantID, appID string) (string, bool, error)
}

type AppIncidentStore interface {
	ListIncidentsByService(ctx context.Context, q contracts.AppIncidentQuery) ([]contracts.Incident, error)
}
