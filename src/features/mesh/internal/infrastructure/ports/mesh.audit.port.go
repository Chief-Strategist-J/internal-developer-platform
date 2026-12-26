/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh AUDIT PORT

  - Records who changed a namespace's mesh enrollment.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/mesh/internal/contracts"
)

type MeshAuditPort interface {
	Record(ctx context.Context, entry contracts.AuditEntry)
}
