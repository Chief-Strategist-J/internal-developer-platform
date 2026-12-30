/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APPS & ENVIRONMENTS POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements AppCatalogRepositoryPort application, environment, storage, activity,
    and atomic outbox/async-operation persistence against PostgreSQL.
 2. Invariants:
    - Zero inline SQL; enforces tenant RLS via withTenantTx; zero inline comments below header.
    - Every function <= 30 non-blank lines; <= 5 parameters.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func insertAppsOutbox(ctx context.Context, tx *sql.Tx, tenantID string, evt ports.OutboxEvent) error {
	if evt.ID == "" || evt.EventType == "" {
		return nil
	}
	payload, err := json.Marshal(evt.Payload)
	if err != nil {
		return sharedErrors.NewInternalError(err.Error())
	}
	_, err = tx.ExecContext(ctx, queries.InsertAppOutboxEvent, evt.ID, tenantID, evt.AggregateID, evt.EventType, string(payload))
	return mapAppsDBError(err)
}

func insertAsyncOpInTx(ctx context.Context, tx *sql.Tx, tenantID string, op contracts.AsyncOperation) error {
	_, err := tx.ExecContext(ctx, queries.InsertAsyncOperation,
		tenantID, op.ID, op.Kind, op.Status, op.Resource.Type, op.Resource.ID,
		op.StatusURL, op.TraceID, op.RequestID, op.CreatedAt, op.CreatedAt)
	return mapAppsDBError(err)
}

func mapAppsDBError(err error) error {
	mapped := classifyAppsDBError(err)
	if mapped == err {
		return mapped
	}
	return atBoundary(mapped, err)
}

func classifyAppsDBError(err error) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch pqErr.Constraint {
		case "do_apps_tenant_name_uk", "do_app_envs_pk", "do_compose_tenant_host_name_uk", "do_apps_pk":
			return sharedErrors.NewDuplicateResourceError("resource already exists", "")
		case "do_app_envs_app_fk", "do_builds_app_fk", "do_app_deployments_app_fk":
			return sharedErrors.NewNotFoundError("referenced application not found")
		}
		if pqErr.Code == "23505" {
			return sharedErrors.NewDuplicateResourceError("resource already exists", "")
		}
		if pqErr.Code == "23514" || pqErr.Code == "23P01" || pqErr.Code == "23502" {
			return sharedErrors.NewValidationError("database constraint violation")
		}
	}
	return mapOrchestratorDBError(err)
}

func marshalOrDefault(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func (r *PostgresOrchestratorRepository) CreateApplication(ctx context.Context, app contracts.Application, evt ports.OutboxEvent) (contracts.Application, error) {
	return instrument.ClientSpanResult(ctx, "db.insert applications", func(ctx context.Context) (contracts.Application, error) {
		err := r.withTenantTx(ctx, app.TenantID, func(tx *sql.Tx) error {
			srcJSON := marshalOrDefault(app.Source, "{}")
			lblJSON := marshalOrDefault(app.Labels, "{}")
			if _, err := tx.ExecContext(ctx, queries.InsertApplication,
				app.TenantID, app.ID, app.Name, app.DisplayName, app.Description, app.Status,
				srcJSON, app.OwnerTeam, lblJSON, app.Version, app.CreatedAt, app.UpdatedAt); err != nil {
				return mapAppsDBError(err)
			}
			return insertAppsOutbox(ctx, tx, app.TenantID, evt)
		})
		return app, err
	})
}

func (r *PostgresOrchestratorRepository) GetApplicationByID(ctx context.Context, tenantID, appID string) (contracts.Application, error) {
	return instrument.ClientSpanResult(ctx, "db.select applications", func(ctx context.Context) (contracts.Application, error) {
		var out contracts.Application
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			app, sErr := scanApplicationRow(tx.QueryRowContext(ctx, queries.SelectApplicationByID, tenantID, appID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("application not found")
			}
			if sErr != nil {
				return mapAppsDBError(sErr)
			}
			out = app
			return nil
		})
		return out, err
	})
}

func (r *PostgresOrchestratorRepository) ListApplications(ctx context.Context, f contracts.AppListFilter) ([]contracts.Application, error) {
	return instrument.ClientSpanResult(ctx, "db.select applications", func(ctx context.Context) ([]contracts.Application, error) {
		items := []contracts.Application{}
		err := r.withTenantTx(ctx, f.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListApplicationsCursor, f.TenantID, f.Status, f.OwnerTeam, f.LastID, f.Limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanApplicationRow(rows)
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

func (r *PostgresOrchestratorRepository) UpdateApplication(ctx context.Context, app contracts.Application, expectedVersion int64, evt ports.OutboxEvent) (contracts.Application, error) {
	return instrument.ClientSpanResult(ctx, "db.update applications", func(ctx context.Context) (contracts.Application, error) {
		err := r.withTenantTx(ctx, app.TenantID, func(tx *sql.Tx) error {
			var nextVer int64
			err := tx.QueryRowContext(ctx, queries.UpdateApplicationOptimistic,
				app.TenantID, app.ID, expectedVersion, app.DisplayName, app.Description,
				marshalOrDefault(app.Source, "{}"), app.OwnerTeam, marshalOrDefault(app.Labels, "{}"),
				app.Status, app.UpdatedAt).Scan(&nextVer)
			if errors.Is(err, sql.ErrNoRows) {
				return sharedErrors.NewPreconditionFailedError("If-Match version does not match current application version")
			}
			if err != nil {
				return mapAppsDBError(err)
			}
			app.Version = nextVer
			return insertAppsOutbox(ctx, tx, app.TenantID, evt)
		})
		return app, err
	})
}

func (r *PostgresOrchestratorRepository) MarkApplicationDeleting(ctx context.Context, app contracts.Application, expectedVersion int64, op contracts.AsyncOperation, evt ports.OutboxEvent) (contracts.AsyncOperation, error) {
	return instrument.ClientSpanResult(ctx, "db.delete applications", func(ctx context.Context) (contracts.AsyncOperation, error) {
		err := r.withTenantTx(ctx, app.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, queries.MarkApplicationDeletingOptimistic, app.TenantID, app.ID, expectedVersion, op.CreatedAt)
			if err != nil {
				return mapAppsDBError(err)
			}
			affected, _ := res.RowsAffected()
			if affected == 0 {
				return sharedErrors.NewPreconditionFailedError("If-Match version does not match current application version")
			}
			if err := insertAsyncOpInTx(ctx, tx, app.TenantID, op); err != nil {
				return err
			}
			return insertAppsOutbox(ctx, tx, app.TenantID, evt)
		})
		return op, err
	})
}

func (r *PostgresOrchestratorRepository) IsRegistryReferenced(ctx context.Context, tenantID, registryID string) (bool, error) {
	return instrument.ClientSpanResult(ctx, "db.select applications", func(ctx context.Context) (bool, error) {
		var cnt int
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			return mapAppsDBError(tx.QueryRowContext(ctx, queries.CountRegistryReferencesInAppsAndBuilds, tenantID, registryID).Scan(&cnt))
		})
		return cnt > 0, err
	})
}

func (r *PostgresOrchestratorRepository) CreateAppEnvironment(ctx context.Context, env contracts.AppEnvironment, evt ports.OutboxEvent) (contracts.AppEnvironment, error) {
	return instrument.ClientSpanResult(ctx, "db.insert app_environments", func(ctx context.Context) (contracts.AppEnvironment, error) {
		err := r.withTenantTx(ctx, env.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.InsertAppEnvironment,
				env.TenantID, env.AppID, env.Name, marshalOrDefault(env.Target, "{}"),
				env.Target.Type, env.Status, env.CurrentDeploymentID, env.RequiresApproval, env.Version, env.CreatedAt); err != nil {
				return mapAppsDBError(err)
			}
			return insertAppsOutbox(ctx, tx, env.TenantID, evt)
		})
		return env, err
	})
}

func (r *PostgresOrchestratorRepository) GetAppEnvironment(ctx context.Context, tenantID, appID, envName string) (contracts.AppEnvironment, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_environments", func(ctx context.Context) (contracts.AppEnvironment, error) {
		var out contracts.AppEnvironment
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			env, sErr := scanAppEnvRow(tx.QueryRowContext(ctx, queries.SelectAppEnvironment, tenantID, appID, envName))
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("application environment not found")
			}
			if sErr != nil {
				return mapAppsDBError(sErr)
			}
			out = env
			return nil
		})
		return out, err
	})
}

func (r *PostgresOrchestratorRepository) ListAppEnvironments(ctx context.Context, tenantID, appID string, limit int, lastName string) ([]contracts.AppEnvironment, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_environments", func(ctx context.Context) ([]contracts.AppEnvironment, error) {
		items := []contracts.AppEnvironment{}
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListAppEnvironmentsCursor, tenantID, appID, lastName, limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanAppEnvRow(rows)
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

func (r *PostgresOrchestratorRepository) ListAppStorage(ctx context.Context, tenantID, appID string) ([]contracts.AppStorageVolume, error) {
	return instrument.ClientSpanResult(ctx, "db.select app_storage_volumes", func(ctx context.Context) ([]contracts.AppStorageVolume, error) {
		items := []contracts.AppStorageVolume{}
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListAppStorageVolumes, tenantID, appID)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var v contracts.AppStorageVolume
				var sz sql.NullInt64
				if err := rows.Scan(&v.ID, &v.Environment, &v.Name, &v.VolumeType, &v.MountPath, &sz, &v.CreatedAt); err != nil {
					return mapAppsDBError(err)
				}
				if sz.Valid {
					val := sz.Int64
					v.SizeBytes = &val
				}
				items = append(items, v)
			}
			return mapAppsDBError(rows.Err())
		})
		return items, err
	})
}

func (r *PostgresOrchestratorRepository) ResolveAppName(ctx context.Context, tenantID, appID string) (string, bool, error) {
	app, err := r.GetApplicationByID(ctx, tenantID, appID)
	if err != nil {
		if sharedErrors.IsNotFoundError(err) {
			return "", false, nil
		}
		return "", false, err
	}
	return app.Name, true, nil
}

func (r *PostgresOrchestratorRepository) FindAppIDByName(ctx context.Context, tenantID, name string) (string, bool, error) {
	id := ""
	err := instrument.ClientSpan(ctx, "db.select application_by_name", func(ctx context.Context) error {
		return r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			err := tx.QueryRowContext(ctx, queries.SelectApplicationIDByName, tenantID, name).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return mapAppsDBError(err)
		})
	})
	return id, id != "", err
}

type appRowScanner interface {
	Scan(dest ...any) error
}

func scanApplicationRow(row appRowScanner) (contracts.Application, error) {
	var out contracts.Application
	var srcRaw, lblRaw []byte
	err := row.Scan(
		&out.TenantID, &out.ID, &out.Name, &out.DisplayName, &out.Description, &out.Status,
		&srcRaw, &out.OwnerTeam, &lblRaw, &out.Version, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return out, err
	}
	if len(srcRaw) > 2 {
		var src contracts.AppSource
		if err := decodeJSON(srcRaw, &src); err != nil {
			return out, err
		}
		out.Source = &src
	}
	if len(lblRaw) > 2 {
		var lbls map[string]string
		if err := decodeJSON(lblRaw, &lbls); err != nil {
			return out, err
		}
		out.Labels = lbls
	}
	return out, nil
}

func scanAppEnvRow(row appRowScanner) (contracts.AppEnvironment, error) {
	var out contracts.AppEnvironment
	var targetRaw []byte
	err := row.Scan(&out.TenantID, &out.AppID, &out.Name, &targetRaw, &out.Status, &out.CurrentDeploymentID, &out.RequiresApproval, &out.Version, &out.CreatedAt)
	if err != nil {
		return out, err
	}
	return out, decodeJSON(targetRaw, &out.Target)
}

func (r *PostgresOrchestratorRepository) ListAppActivity(ctx context.Context, f contracts.AppActivityFilter) ([]contracts.ApplicationActivityEntry, error) {
	return instrument.ClientSpanResult(ctx, "db.select application_deployments", func(ctx context.Context) ([]contracts.ApplicationActivityEntry, error) {
		deps, err := r.ListAppDeployments(ctx, contracts.AppDeployFilter{TenantID: f.TenantID, AppID: f.AppID, Environment: f.Env, Limit: f.Limit, LastID: f.LastID})
		if err != nil {
			return nil, err
		}
		out := make([]contracts.ApplicationActivityEntry, 0, len(deps))
		for _, d := range deps {
			if f.ActType == "" || f.ActType == "DEPLOYMENT" {
				out = append(out, contracts.ApplicationActivityEntry{
					ID: d.ID, Type: "DEPLOYMENT", OccurredAt: d.CreatedAt, Actor: d.RequestedBy,
					Summary:  "Deployment " + d.ID + " to " + d.Environment + " (" + d.Status + ")",
					Resource: &contracts.ResourceRef{Type: "DEPLOYMENT", ID: d.ID},
				})
			}
		}
		return out, nil
	})
}

func nullTimePtr(nt sql.NullTime) *time.Time {
	if !nt.Valid {
		return nil
	}
	t := nt.Time.UTC()
	return &t
}
