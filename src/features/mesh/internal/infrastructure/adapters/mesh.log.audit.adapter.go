/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh LOG AUDIT ADAPTER

  - Writes one structured audit line per enrollment change; only identifiers and names are logged.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
)

var _ ports.MeshAuditPort = LogAuditAdapter{}

type LogAuditAdapter struct{}

func (LogAuditAdapter) Record(ctx context.Context, entry contracts.AuditEntry) {
	observability.GetLogger().Info(ctx, contracts.LogEventMeshAudit,
		observability.String("action", entry.Action),
		observability.String("tenant_id", entry.TenantID),
		observability.String("actor_id", entry.ActorID),
		observability.String("cluster_id", entry.ClusterID),
		observability.String("namespace", entry.Namespace),
	)
}
