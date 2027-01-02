/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only the module, BuildModule and its Config.
 2. Invariants:
    - Only src/app/ and src/main.go may import this root package (L-01, X-05).
    - Zero inline comments below this header.
*/
package incidentmanagement

import (
	"context"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
)

type Config = contracts.Config

type MemberLookup = contracts.MemberLookup

type OncallSecrets = contracts.OncallSecrets

type AuditRecorder = contracts.AuditRecorder

type IncidentAppLookupBridge interface {
	GetAppName(ctx context.Context, tenantID, appID string) (string, bool, error)
}
