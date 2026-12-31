/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INCIDENT MANAGEMENT READ ADAPTER (V.3 role 11)

 1. Role:
    - Reads one incident and its timeline inside the tenant unit of work.
 2. Invariants:
    - No row is locked. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"encoding/json"

	"internal-developer-platform/src/features/incident-management/internal/contracts"
	"internal-developer-platform/src/features/incident-management/internal/infrastructure/queries"
)

func (a *PostgresAdapter) GetIncident(ctx context.Context, tenantID, id string) (contracts.Incident, error) {
	return first(selectRows(ctx, "db.select incidents", queries.FlowSelectIncident, scanIncident, tenantID, id))
}

func scanTimeline(row scanner) (e contracts.TimelineEntry, err error) {
	var raw []byte
	if err = row.Scan(&e.ID, &e.TenantID, &e.IncidentID, &e.Kind, &e.AlertKey, &raw, &e.OccurredAt, &e.Tie); err != nil {
		return e, err
	}
	return e, json.Unmarshal(raw, &e.Detail)
}

func (a *PostgresAdapter) ListTimeline(ctx context.Context, q contracts.TimelineQuery) ([]contracts.TimelineEntry, error) {
	return selectRows(ctx, "db.select incident_timeline", queries.FlowListTimeline, scanTimeline, q.TenantID, q.IncidentID, q.AfterAt, q.AfterTie, q.Limit)
}
