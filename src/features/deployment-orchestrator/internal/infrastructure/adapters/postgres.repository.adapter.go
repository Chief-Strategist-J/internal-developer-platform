/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Persists deployment orchestration runs to PostgreSQL using centralized queries.
 2. Invariants:
    - Zero inline SQL; enforces tenant transaction context; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type PostgresOrchestratorRepository struct {
	db *sql.DB
}

func NewPostgresOrchestratorRepository(db *sql.DB) *PostgresOrchestratorRepository {
	return &PostgresOrchestratorRepository{db: db}
}

func (r *PostgresOrchestratorRepository) withTenantTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, queries.SetTenantContext, tenantID); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	return nil
}

func (r *PostgresOrchestratorRepository) SaveRun(ctx context.Context, run contracts.DeploymentRun) error {
	return instrument.ClientSpan(ctx, "db.insert deployment_runs", func(ctx context.Context) error {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "INSERT"),
			attribute.String("db.sql.table", "deployment_orchestrator.deployment_runs"),
			attribute.String("tenant.id", run.TenantID),
		)
		stagesBytes, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.InsertDeploymentRun,
				run.ID, run.TenantID, run.ServiceName, run.Namespace, run.Environment,
				run.ImageRepository, run.ImageDigest, run.Port, run.Replicas, run.Strategy,
				string(run.Status), run.EndpointURL, run.FailureReason, string(stagesBytes),
				run.CreatedAt.UTC(), run.UpdatedAt.UTC())
			if execErr != nil {
				return sharedErrors.NewInternalError(execErr.Error())
			}
			return nil
		})
	})
}

func (r *PostgresOrchestratorRepository) UpdateRun(ctx context.Context, run contracts.DeploymentRun) error {
	return instrument.ClientSpan(ctx, "db.update deployment_runs", func(ctx context.Context) error {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "UPDATE"),
			attribute.String("db.sql.table", "deployment_orchestrator.deployment_runs"),
			attribute.String("tenant.id", run.TenantID),
		)
		stagesBytes, err := json.Marshal(run.Stages)
		if err != nil {
			return sharedErrors.NewInternalError(err.Error())
		}
		return r.withTenantTx(ctx, run.TenantID, func(tx *sql.Tx) error {
			_, execErr := tx.ExecContext(ctx, queries.UpdateDeploymentRun,
				run.TenantID, run.ID, string(run.Status), run.EndpointURL,
				run.FailureReason, string(stagesBytes), run.UpdatedAt.UTC())
			if execErr != nil {
				return sharedErrors.NewInternalError(execErr.Error())
			}
			_, transErr := tx.ExecContext(ctx, queries.InsertDeploymentRunTransition,
				run.ID+"_final_"+string(run.Status), run.TenantID, run.ID, "CHECKING_GATES", string(run.Status), run.FailureReason)
			if transErr != nil {
				return sharedErrors.NewInternalError(transErr.Error())
			}
			return nil
		})
	})
}

func (r *PostgresOrchestratorRepository) GetRunByID(ctx context.Context, tenantID string, id string) (*contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs", func(ctx context.Context) (*contracts.DeploymentRun, error) {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "deployment_orchestrator.deployment_runs"),
			attribute.String("tenant.id", tenantID),
		)
		var out contracts.DeploymentRun
		var found bool
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(ctx, queries.SelectDeploymentRunByID, tenantID, id)
			var statusStr, stagesRaw string
			scanErr := row.Scan(
				&out.ID, &out.TenantID, &out.ServiceName, &out.Namespace, &out.Environment,
				&out.ImageRepository, &out.ImageDigest, &out.Port, &out.Replicas, &out.Strategy,
				&statusStr, &out.EndpointURL, &out.FailureReason, &stagesRaw, &out.CreatedAt, &out.UpdatedAt)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			if scanErr != nil {
				return sharedErrors.NewInternalError(scanErr.Error())
			}
			out.Status = contracts.RunStatus(statusStr)
			if stagesRaw != "" {
				_ = json.Unmarshal([]byte(stagesRaw), &out.Stages)
			}
			found = true
			return nil
		})
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, nil
		}
		return &out, nil
	})
}

func (r *PostgresOrchestratorRepository) ListRuns(ctx context.Context, tenantID string) ([]contracts.DeploymentRun, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_runs list", func(ctx context.Context) ([]contracts.DeploymentRun, error) {
		instrument.SetAttrs(ctx,
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", "SELECT"),
			attribute.String("db.sql.table", "deployment_orchestrator.deployment_runs"),
			attribute.String("tenant.id", tenantID),
		)
		runs := make([]contracts.DeploymentRun, 0)
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, queryErr := tx.QueryContext(ctx, queries.ListDeploymentRunsByTenant, tenantID)
			if queryErr != nil {
				return sharedErrors.NewInternalError(queryErr.Error())
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var item contracts.DeploymentRun
				var statusStr, stagesRaw string
				if scanErr := rows.Scan(
					&item.ID, &item.TenantID, &item.ServiceName, &item.Namespace, &item.Environment,
					&item.ImageRepository, &item.ImageDigest, &item.Port, &item.Replicas, &item.Strategy,
					&statusStr, &item.EndpointURL, &item.FailureReason, &stagesRaw, &item.CreatedAt, &item.UpdatedAt); scanErr != nil {
					return sharedErrors.NewInternalError(scanErr.Error())
				}
				item.Status = contracts.RunStatus(statusStr)
				if stagesRaw != "" {
					_ = json.Unmarshal([]byte(stagesRaw), &item.Stages)
				}
				runs = append(runs, item)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
		return runs, nil
	})
}
