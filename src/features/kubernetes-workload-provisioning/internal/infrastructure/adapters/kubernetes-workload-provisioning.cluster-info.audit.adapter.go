/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION AUDIT ADAPTER (V.3 role 15)

 1. Role:
    - Records every successful cluster create (and dry run) as a structured audit log line.
 2. Invariants:
    - Only opaque identifiers and resource names are logged; never tokens, bodies or secrets.
    - A platform-audit-trail bridge replaces this adapter later. Zero inline comments below this header.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/observability"
)

type LogClusterAuditAdapter struct{}

func NewLogClusterAuditAdapter() *LogClusterAuditAdapter {
	return &LogClusterAuditAdapter{}
}

func (a *LogClusterAuditAdapter) Record(ctx context.Context, entry contracts.ClusterAuditEntry) {
	dry := "false"
	if entry.DryRun {
		dry = "true"
	}
	observability.GetLogger().Info(ctx, contracts.LogEventClusterInfo,
		observability.String("action", entry.Action),
		observability.String("tenant_id", entry.TenantID),
		observability.String("actor_id", entry.ActorID),
		observability.String("target", entry.Target),
		observability.String("dry_run", dry),
	)
}
