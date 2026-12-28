/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh STORE PORT

  - Operator settings and the audit outbox.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/mesh/internal/contracts"
)

type MeshLimitsPort interface {
	Limits(ctx context.Context) (contracts.PlatformSettings, error)
}

type MeshStorePort interface {
	MeshLimitsPort
	Settings(ctx context.Context) (contracts.PlatformSettings, error)
	SaveSettings(ctx context.Context, scope contracts.Scope, next contracts.PlatformSettings) error
	Record(ctx context.Context, entry contracts.AuditEntry) error
}
