/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES APPLICATION DEPLOYMENT APPROVAL ADAPTER (V.3 role 11)

 1. Role:
    - Lists deployments awaiting approval and records a decision with its event in one transaction.
 2. Invariants:
    - The write is guarded by version and state; zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (r *PostgresOrchestratorRepository) ListAwaitingApproval(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.ApplicationDeployment, error) {
	return instrument.ClientSpanResult(ctx, "db.select application_deployments", func(ctx context.Context) ([]contracts.ApplicationDeployment, error) {
		items := []contracts.ApplicationDeployment{}
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListAwaitingApprovalCursor, tenantID, lastID, limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanAppDeployRow(rows)
				if sErr != nil {
					return mapAppsDBError(sErr)
				}
				items = append(items, item)
			}
			return mapAppsDBError(rows.Err())
		})
		return items, err
	})
}

func (r *PostgresOrchestratorRepository) DecideAppDeployment(ctx context.Context, dep contracts.ApplicationDeployment, actorID string, evt ports.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.update application_deployments", func(ctx context.Context) error {
		return r.withTenantTx(ctx, dep.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, queries.DecideAppDeployment, dep.TenantID, dep.ID, dep.Version, dep.Status, marshalOrDefault(dep.Failure, "null"), actorID)
			if err != nil {
				return mapAppsDBError(err)
			}
			if n, err := res.RowsAffected(); err != nil || n != 1 {
				return sharedErrors.NewConflictError("deployment changed before the decision was recorded")
			}
			if dep.Status == contracts.DeploymentRejected {
				if _, err := tx.ExecContext(ctx, queries.UpdateDeploymentOperation, dep.TenantID, dep.ID, contracts.DeploymentCancelled); err != nil {
					return mapAppsDBError(err)
				}
			}
			return insertAppsOutbox(ctx, tx, dep.TenantID, evt)
		})
	})
}
