/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD MONITORING PORTS (V.3 role 08)

 1. Role:
    - CloudCredentials opens a session on the tenant's approved cloud connection; CloudMonitoring has one adapter per provider.
 2. Invariants:
    - The provider of the session, never the caller, selects the adapter. Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type CloudCredentials interface {
	CloudCredential(ctx context.Context, tenantID, connectionID string) (contracts.CloudCredential, error)
}

type CloudMonitoring interface {
	Read(ctx context.Context, credential contracts.CloudCredential, query contracts.CloudQuery) (contracts.CloudResult, error)
}
