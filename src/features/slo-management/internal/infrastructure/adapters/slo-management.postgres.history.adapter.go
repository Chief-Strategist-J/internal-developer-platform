/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SLO MANAGEMENT HISTORY ADAPTER (V.3 role 11)

 1. Role:
    - Reads a page of evaluations inside the tenant transaction.
 2. Invariants:
    - Read only. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
)

func (a *PostgresSLORepositoryAdapter) ListEvaluationsBySLO(ctx context.Context, tenantID, sloID, afterID string, limit int) ([]contracts.SLOEvaluation, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.list_evaluations", func(c context.Context) ([]contracts.SLOEvaluation, error) {
		out := []contracts.SLOEvaluation{}
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(c, queries.FlowListEvaluationsBySLO, tenantID, sloID, afterID, limit)
			if err != nil {
				return mapPGError("list evaluations", err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				rec, sErr := scanEvaluation(rows)
				if sErr != nil {
					return mapPGError("scan evaluation", sErr)
				}
				out = append(out, rec)
			}
			return mapPGError("list evaluations", rows.Err())
		})
		return out, err
	})
}
