/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Scans unfinished Kubernetes application deployments and persists progress, operation status and outbox event in one transaction.
 2. Invariants:
    - A stale version writes nothing; zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (r *PostgresOrchestratorRepository) ListExecutableAppDeployments(ctx context.Context, deadlineSeconds, limit int) ([]ports.ExecutableDeployment, error) {
	return instrument.ClientSpanResult(ctx, "db.select application_deployments executable", func(ctx context.Context) ([]ports.ExecutableDeployment, error) {
		var out []ports.ExecutableDeployment
		err := r.withScanTx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.EnableReaperScan); err != nil {
				return mapAppsDBError(err)
			}
			return collectExecutable(ctx, tx, deadlineSeconds, limit, &out)
		})
		return out, err
	})
}

func collectExecutable(ctx context.Context, tx *sql.Tx, deadlineSeconds, limit int, out *[]ports.ExecutableDeployment) error {
	rows, err := tx.QueryContext(ctx, queries.ListExecutableAppDeployments, deadlineSeconds, limit)
	if err != nil {
		return mapAppsDBError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item ports.ExecutableDeployment
		if err := rows.Scan(&item.TenantID, &item.ID, &item.Superseded, &item.Expired); err != nil {
			return mapAppsDBError(err)
		}
		*out = append(*out, item)
	}
	return mapAppsDBError(rows.Err())
}

// maxEventMessage is the maxLength of DeploymentEvent.message in the API contract.
const maxEventMessage = 2000

func (r *PostgresOrchestratorRepository) SaveAppDeploymentProgress(ctx context.Context, dep contracts.ApplicationDeployment, evt ports.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.update application_deployments progress", func(ctx context.Context) error {
		return r.withTenantTx(ctx, dep.TenantID, func(tx *sql.Tx) error {
			terminal := evt.EventType != ""
			res, err := tx.ExecContext(ctx, queries.UpdateAppDeploymentProgress, dep.TenantID, dep.ID, dep.Version,
				dep.Status, marshalOrDefault(dep.Phases, "[]"), marshalOrDefault(dep.Failure, "null"), terminal)
			if err != nil {
				return mapAppsDBError(err)
			}
			n, err := res.RowsAffected()
			if err != nil || n == 0 {
				return errors.Join(mapAppsDBError(err), sharedErrors.NewConflictError("the deployment changed while it was being advanced"))
			}
			if err := insertPhaseEvent(ctx, tx, dep); err != nil {
				return err
			}
			if !terminal {
				return nil
			}
			return finishAppDeployment(ctx, tx, dep, evt)
		})
	})
}

func insertPhaseEvent(ctx context.Context, tx *sql.Tx, dep contracts.ApplicationDeployment) error {
	if len(dep.Phases) == 0 {
		return nil
	}
	phase, severity := dep.Phases[len(dep.Phases)-1], "INFO"
	message := phase.Name + " " + phase.Status
	if phase.Message != "" {
		message += ": " + phase.Message
	}
	switch {
	case dep.Status == contracts.DeploymentCancelled:
		severity = "WARNING"
	case phase.Status == contracts.PhaseFailed:
		severity = "ERROR"
	}
	_, err := tx.ExecContext(ctx, queries.InsertDeploymentEvent, dep.TenantID, dep.ID, phase.Name, severity, strings.ToValidUTF8(message[:min(len(message), maxEventMessage)], ""))
	return mapAppsDBError(err)
}

func (r *PostgresOrchestratorRepository) ClaimAppDeployment(ctx context.Context, tenantID, depID string, leaseSeconds int) (bool, error) {
	return instrument.ClientSpanResult(ctx, "db.update application_deployments lease", func(ctx context.Context) (bool, error) {
		claimed := false
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, queries.ClaimAppDeployment, tenantID, depID, leaseSeconds)
			if err != nil {
				return mapAppsDBError(err)
			}
			n, err := res.RowsAffected()
			claimed = n == 1
			return mapAppsDBError(err)
		})
		return claimed, err
	})
}

func (r *PostgresOrchestratorRepository) GetAppDeploymentNetwork(ctx context.Context, tenantID, depID string) (*contracts.DeploymentNetwork, error) {
	return instrument.ClientSpanResult(ctx, "db.select application_deployment_network", func(ctx context.Context) (*contracts.DeploymentNetwork, error) {
		var network *contracts.DeploymentNetwork
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			var n contracts.DeploymentNetwork
			err := tx.QueryRowContext(ctx, queries.SelectAppDeploymentNetwork, tenantID, depID).Scan(&n.MeshEnabled, &n.DomainID, &n.Path, &n.GatewayID)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			network = &n
			return mapAppsDBError(err)
		})
		return network, err
	})
}

func finishAppDeployment(ctx context.Context, tx *sql.Tx, dep contracts.ApplicationDeployment, evt ports.OutboxEvent) error {
	if _, err := tx.ExecContext(ctx, queries.UpdateDeploymentOperation, dep.TenantID, dep.ID, dep.Status); err != nil {
		return mapAppsDBError(err)
	}
	if dep.Status == contracts.DeploymentSucceeded {
		if _, err := tx.ExecContext(ctx, queries.UpdateEnvironmentCurrentDeployment, dep.TenantID, dep.AppID, dep.Environment, dep.ID); err != nil {
			return mapAppsDBError(err)
		}
	}
	return insertAppsOutbox(ctx, tx, dep.TenantID, evt)
}
