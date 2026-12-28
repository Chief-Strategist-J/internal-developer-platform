/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILDS & COMPOSE POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements build, deployment, log, event, and compose project queries on PostgresOrchestratorRepository.
 2. Invariants:
    - Every public method wraps DB access in a CLIENT span; zero inline comments below header.
    - Every function <= 30 non-blank lines; <= 5 parameters.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (r *PostgresOrchestratorRepository) CreateBuild(ctx context.Context, build contracts.Build, evt ports.OutboxEvent) (contracts.Build, error) {
	return instrument.ClientSpanResult(ctx, "db.insert builds", func(ctx context.Context) (contracts.Build, error) {
		err := r.withTenantTx(ctx, build.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.InsertBuild,
				build.TenantID, build.ID, build.AppID, build.Status,
				marshalOrDefault(build.Trigger, "{}"), marshalOrDefault(build.Source, "{}"),
				build.DockerfilePath, build.ContextDir, marshalOrDefault(build.Stages, "[]"),
				marshalOrDefault(build.ImageRef, "null"), build.RegistryID, marshalOrDefault(build.Scan, "null"),
				build.RetryOfBuildID, build.FailureStage, build.FailureMessage, "{}", "[]",
				build.Version, build.CreatedAt, build.StartedAt, build.CompletedAt); err != nil {
				return mapAppsDBError(err)
			}
			return insertAppsOutbox(ctx, tx, build.TenantID, evt)
		})
		return build, err
	})
}

func (r *PostgresOrchestratorRepository) GetBuildByID(ctx context.Context, tenantID, buildID string) (contracts.Build, error) {
	return instrument.ClientSpanResult(ctx, "db.select builds", func(ctx context.Context) (contracts.Build, error) {
		var out contracts.Build
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			b, sErr := scanBuildRow(tx.QueryRowContext(ctx, queries.SelectBuildByID, tenantID, buildID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("build not found")
			}
			if sErr != nil {
				return mapAppsDBError(sErr)
			}
			out = b
			return nil
		})
		return out, err
	})
}

func (r *PostgresOrchestratorRepository) ListBuildsByApp(ctx context.Context, f contracts.BuildListFilter) ([]contracts.Build, error) {
	return instrument.ClientSpanResult(ctx, "db.select builds", func(ctx context.Context) ([]contracts.Build, error) {
		items := []contracts.Build{}
		err := r.withTenantTx(ctx, f.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListBuildsByAppCursor, f.TenantID, f.AppID, f.Status, f.LastID, f.Limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				b, sErr := scanBuildRow(rows)
				if sErr != nil {
					return mapAppsDBError(sErr)
				}
				items = append(items, b)
			}
			return mapAppsDBError(rows.Err())
		})
		return items, err
	})
}

func execCancellable(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return mapAppsDBError(err)
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return sharedErrors.NewConflictError("build is already in terminal state")
}

func (r *PostgresOrchestratorRepository) CancelBuild(ctx context.Context, tenantID, buildID string, op contracts.AsyncOperation, evt ports.OutboxEvent) (contracts.AsyncOperation, error) {
	return instrument.ClientSpanResult(ctx, "db.update builds", func(ctx context.Context) (contracts.AsyncOperation, error) {
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			if err := execCancellable(ctx, tx, queries.UpdateBuildCancel, tenantID, buildID, op.CreatedAt); err != nil {
				return err
			}
			if err := insertAsyncOpInTx(ctx, tx, tenantID, op); err != nil {
				return err
			}
			return insertAppsOutbox(ctx, tx, tenantID, evt)
		})
		return op, err
	})
}

func (r *PostgresOrchestratorRepository) ListBuildLogs(ctx context.Context, f contracts.ResourceLogFilter) ([]contracts.LogLine, error) {
	f.Kind = "BUILD"
	return r.listResourceLogs(ctx, f)
}

func (r *PostgresOrchestratorRepository) ListDeploymentLogs(ctx context.Context, tenantID, depID string, afterSeq int64, limit int) ([]contracts.LogLine, error) {
	return r.listResourceLogs(ctx, contracts.ResourceLogFilter{TenantID: tenantID, Kind: "DEPLOYMENT", ResID: depID, AfterSeq: afterSeq, Limit: limit})
}

func (r *PostgresOrchestratorRepository) ListComposeLogs(ctx context.Context, tenantID, projectID, serviceName string, tail int) ([]contracts.LogLine, error) {
	return r.listResourceLogs(ctx, contracts.ResourceLogFilter{TenantID: tenantID, Kind: "COMPOSE", ResID: projectID, Stage: serviceName, Limit: tail, Newest: true})
}

func (r *PostgresOrchestratorRepository) listResourceLogs(ctx context.Context, f contracts.ResourceLogFilter) ([]contracts.LogLine, error) {
	return instrument.ClientSpanResult(ctx, "db.select execution_logs", func(ctx context.Context) ([]contracts.LogLine, error) {
		lines := []contracts.LogLine{}
		err := r.withTenantTx(ctx, f.TenantID, func(tx *sql.Tx) error {
			query, args := queries.ListExecutionLogs, []any{f.TenantID, f.Kind, f.ResID, f.Stage, f.AfterSeq, f.Limit}
			if f.Newest {
				query, args = queries.ListExecutionLogsTail, []any{f.TenantID, f.Kind, f.ResID, f.Stage, f.Limit}
			}
			rows, err := tx.QueryContext(ctx, query, args...)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var l contracts.LogLine
				if err := rows.Scan(&l.Sequence, &l.Timestamp, &l.Stream, &l.Source, &l.Message); err != nil {
					return mapAppsDBError(err)
				}
				lines = append(lines, l)
			}
			return mapAppsDBError(rows.Err())
		})
		return lines, err
	})
}

func (r *PostgresOrchestratorRepository) ListBuildArtifacts(ctx context.Context, tenantID, buildID, lastID string, limit int) ([]contracts.BuildArtifact, error) {
	return instrument.ClientSpanResult(ctx, "db.select build_artifacts", func(ctx context.Context) ([]contracts.BuildArtifact, error) {
		items := []contracts.BuildArtifact{}
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListBuildArtifactsCursor, tenantID, buildID, lastID, limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanBuildArtifactRow(rows)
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

func scanBuildArtifactRow(row appRowScanner) (contracts.BuildArtifact, error) {
	var a contracts.BuildArtifact
	var sz sql.NullInt64
	if err := row.Scan(&a.TenantID, &a.ID, &a.Kind, &a.Name, &a.Digest, &sz, &a.Location, &a.Immutable, &a.CreatedAt); err != nil {
		return a, err
	}
	if sz.Valid {
		v := sz.Int64
		a.SizeBytes = &v
	}
	return a, nil
}

func (r *PostgresOrchestratorRepository) CreateAppDeployment(ctx context.Context, dep contracts.ApplicationDeployment, op contracts.AsyncOperation, evt ports.OutboxEvent) (contracts.AsyncOperation, error) {
	return instrument.ClientSpanResult(ctx, "db.insert application_deployments", func(ctx context.Context) (contracts.AsyncOperation, error) {
		err := r.withTenantTx(ctx, dep.TenantID, func(tx *sql.Tx) error {
			if err := execInsertAppDeployment(ctx, tx, dep); err != nil {
				return err
			}
			if err := execInsertDeploymentNetwork(ctx, tx, dep); err != nil {
				return err
			}
			if err := insertAsyncOpInTx(ctx, tx, dep.TenantID, op); err != nil {
				return err
			}
			return insertAppsOutbox(ctx, tx, dep.TenantID, evt)
		})
		return op, err
	})
}

func execInsertDeploymentNetwork(ctx context.Context, tx *sql.Tx, dep contracts.ApplicationDeployment) error {
	n := dep.Network
	if n == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, queries.InsertAppDeploymentNetwork, dep.TenantID, dep.ID, n.MeshEnabled, n.DomainID, n.Path, n.GatewayID)
	return mapAppsDBError(err)
}

func execInsertAppDeployment(ctx context.Context, tx *sql.Tx, dep contracts.ApplicationDeployment) error {
	_, err := tx.ExecContext(ctx, queries.InsertAppDeployment,
		dep.TenantID, dep.ID, dep.AppID, dep.Environment,
		marshalOrDefault(dep.Target, "{}"), marshalOrDefault(dep.Image, "{}"),
		marshalOrDefault(dep.Runtime, "{}"), marshalOrDefault(dep.Strategy, "{}"),
		dep.Status, marshalOrDefault(dep.Phases, "[]"),
		marshalOrDefault(dep.Failure, "null"), marshalOrDefault(dep.Rollback, "null"),
		dep.BuildID, dep.PreviousDeploymentID, dep.Reason, marshalOrDefault(dep.RequestedBy, "{}"),
		dep.Version, dep.CreatedAt, dep.UpdatedAt, dep.CompletedAt)
	return mapAppsDBError(err)
}

func (r *PostgresOrchestratorRepository) GetAppDeploymentByID(ctx context.Context, tenantID, depID string) (contracts.ApplicationDeployment, error) {
	return instrument.ClientSpanResult(ctx, "db.select application_deployments", func(ctx context.Context) (contracts.ApplicationDeployment, error) {
		var out contracts.ApplicationDeployment
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			d, sErr := scanAppDeployRow(tx.QueryRowContext(ctx, queries.SelectAppDeploymentByID, tenantID, depID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("deployment not found")
			}
			if sErr != nil {
				return mapAppsDBError(sErr)
			}
			out = d
			return nil
		})
		return out, err
	})
}

func (r *PostgresOrchestratorRepository) GetLatestReadyAppDeployment(ctx context.Context, tenantID, appID, envName string) (contracts.ApplicationDeployment, bool, error) {
	type readyRes struct {
		dep   contracts.ApplicationDeployment
		found bool
	}
	res, err := instrument.ClientSpanResult(ctx, "db.select application_deployments", func(ctx context.Context) (readyRes, error) {
		var out readyRes
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			d, sErr := scanAppDeployRow(tx.QueryRowContext(ctx, queries.SelectLatestReadyAppDeployment, tenantID, appID, envName))
			if errors.Is(sErr, sql.ErrNoRows) {
				return nil
			}
			if sErr != nil {
				return mapAppsDBError(sErr)
			}
			out = readyRes{dep: d, found: true}
			return nil
		})
		return out, err
	})
	return res.dep, res.found, err
}

func (r *PostgresOrchestratorRepository) ListAppDeployments(ctx context.Context, f contracts.AppDeployFilter) ([]contracts.ApplicationDeployment, error) {
	return instrument.ClientSpanResult(ctx, "db.select application_deployments", func(ctx context.Context) ([]contracts.ApplicationDeployment, error) {
		items := []contracts.ApplicationDeployment{}
		err := r.withTenantTx(ctx, f.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListAppDeploymentsCursor, f.TenantID, f.AppID, f.Environment, f.Status, f.LastID, f.Limit+1)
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

func (r *PostgresOrchestratorRepository) CancelAppDeployment(ctx context.Context, tenantID, depID string, op contracts.AsyncOperation, evt ports.OutboxEvent) (contracts.AsyncOperation, error) {
	return instrument.ClientSpanResult(ctx, "db.update application_deployments", func(ctx context.Context) (contracts.AsyncOperation, error) {
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.UpdateAppDeploymentCancel, tenantID, depID, op.CreatedAt); err != nil {
				return mapAppsDBError(err)
			}
			if err := insertAsyncOpInTx(ctx, tx, tenantID, op); err != nil {
				return err
			}
			return insertAppsOutbox(ctx, tx, tenantID, evt)
		})
		return op, err
	})
}

func (r *PostgresOrchestratorRepository) ListDeploymentEvents(ctx context.Context, tenantID, depID string, lastSeq int64, limit int) ([]contracts.DeploymentEvent, error) {
	return instrument.ClientSpanResult(ctx, "db.select deployment_events", func(ctx context.Context) ([]contracts.DeploymentEvent, error) {
		items := []contracts.DeploymentEvent{}
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListDeploymentEventsCursor, tenantID, depID, lastSeq, limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var e contracts.DeploymentEvent
				if err := rows.Scan(&e.ID, &e.Sequence, &e.Phase, &e.Severity, &e.Message, &e.OccurredAt); err != nil {
					return mapAppsDBError(err)
				}
				items = append(items, e)
			}
			return mapAppsDBError(rows.Err())
		})
		return items, err
	})
}

func (r *PostgresOrchestratorRepository) CreateComposeProject(ctx context.Context, proj contracts.ComposeProject, evt ports.OutboxEvent) (contracts.ComposeProject, error) {
	return instrument.ClientSpanResult(ctx, "db.insert compose_projects", func(ctx context.Context) (contracts.ComposeProject, error) {
		err := r.withTenantTx(ctx, proj.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.InsertComposeProject,
				proj.TenantID, proj.ID, proj.Name, proj.HostID, proj.AppID, proj.Environment, proj.Status,
				marshalOrDefault(proj.File, "{}"), marshalOrDefault(proj.Services, "[]"),
				proj.Revision, marshalOrDefault(proj.LastOperation, "null"),
				proj.Version, proj.CreatedAt, proj.UpdatedAt); err != nil {
				return mapAppsDBError(err)
			}
			return insertAppsOutbox(ctx, tx, proj.TenantID, evt)
		})
		return proj, err
	})
}

func (r *PostgresOrchestratorRepository) GetComposeProjectByID(ctx context.Context, tenantID, projectID string) (contracts.ComposeProject, error) {
	return instrument.ClientSpanResult(ctx, "db.select compose_projects", func(ctx context.Context) (contracts.ComposeProject, error) {
		var out contracts.ComposeProject
		err := r.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			p, sErr := scanComposeRow(tx.QueryRowContext(ctx, queries.SelectComposeProjectByID, tenantID, projectID))
			if errors.Is(sErr, sql.ErrNoRows) {
				return sharedErrors.NewNotFoundError("compose project not found")
			}
			if sErr != nil {
				return mapAppsDBError(sErr)
			}
			out = p
			return nil
		})
		return out, err
	})
}

func (r *PostgresOrchestratorRepository) ListComposeProjects(ctx context.Context, f contracts.ComposeListFilter) ([]contracts.ComposeProject, error) {
	return instrument.ClientSpanResult(ctx, "db.select compose_projects", func(ctx context.Context) ([]contracts.ComposeProject, error) {
		items := []contracts.ComposeProject{}
		err := r.withTenantTx(ctx, f.TenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, queries.ListComposeProjectsCursor, f.TenantID, f.HostID, f.AppID, f.Status, f.LastID, f.Limit+1)
			if err != nil {
				return mapAppsDBError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				item, sErr := scanComposeRow(rows)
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

func (r *PostgresOrchestratorRepository) RecordComposeOperation(ctx context.Context, proj contracts.ComposeProject, op contracts.AsyncOperation, evt ports.OutboxEvent) (contracts.AsyncOperation, error) {
	return instrument.ClientSpanResult(ctx, "db.update compose_projects", func(ctx context.Context) (contracts.AsyncOperation, error) {
		err := r.withTenantTx(ctx, proj.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, queries.UpdateComposeProjectState,
				proj.TenantID, proj.ID, proj.Status, marshalOrDefault(op, "null"), op.CreatedAt); err != nil {
				return mapAppsDBError(err)
			}
			if err := insertAsyncOpInTx(ctx, tx, proj.TenantID, op); err != nil {
				return err
			}
			return insertAppsOutbox(ctx, tx, proj.TenantID, evt)
		})
		return op, err
	})
}

func scanBuildRow(row appRowScanner) (contracts.Build, error) {
	var b contracts.Build
	var trigRaw, srcRaw, stgRaw, imgRaw, scanRaw []byte
	var startedAt, completedAt sql.NullTime
	err := row.Scan(
		&b.TenantID, &b.ID, &b.AppID, &b.Status, &trigRaw, &srcRaw, &b.DockerfilePath, &b.ContextDir,
		&stgRaw, &imgRaw, &b.RegistryID, &scanRaw, &b.RetryOfBuildID, &b.FailureStage, &b.FailureMessage,
		&b.Version, &b.CreatedAt, &startedAt, &completedAt,
	)
	if err != nil {
		return b, err
	}
	b.StartedAt, b.CompletedAt = nullTimePtr(startedAt), nullTimePtr(completedAt)
	return b, unmarshalBuildJSON(&b, buildRawCols{trig: trigRaw, src: srcRaw, stg: stgRaw, img: imgRaw, scan: scanRaw})
}

type buildRawCols struct {
	trig, src, stg, img, scan []byte
}

func unmarshalBuildJSON(b *contracts.Build, r buildRawCols) error {
	if err := errors.Join(decodeJSON(r.trig, &b.Trigger), decodeJSON(r.src, &b.Source), decodeJSON(r.stg, &b.Stages)); err != nil {
		return err
	}
	if b.Stages == nil {
		b.Stages = []contracts.BuildStage{}
	}
	if len(r.img) > 2 && string(r.img) != "null" {
		var img contracts.ImageRef
		if err := decodeJSON(r.img, &img); err != nil {
			return err
		}
		b.ImageRef = &img
	}
	if len(r.scan) > 2 && string(r.scan) != "null" {
		var sc contracts.BuildScanSummary
		if err := decodeJSON(r.scan, &sc); err != nil {
			return err
		}
		b.Scan = &sc
	}
	return nil
}

func scanAppDeployRow(row appRowScanner) (contracts.ApplicationDeployment, error) {
	var d contracts.ApplicationDeployment
	var tgtRaw, imgRaw, runRaw, strRaw, phRaw, failRaw, rbRaw, reqRaw []byte
	var completedAt sql.NullTime
	err := row.Scan(
		&d.TenantID, &d.ID, &d.AppID, &d.Environment, &tgtRaw, &imgRaw, &runRaw, &strRaw,
		&d.Status, &phRaw, &failRaw, &rbRaw, &d.BuildID, &d.PreviousDeploymentID, &d.Reason,
		&reqRaw, &d.Version, &d.CreatedAt, &d.UpdatedAt, &completedAt,
	)
	if err != nil {
		return d, err
	}
	d.CompletedAt = nullTimePtr(completedAt)
	return d, unmarshalDeployJSON(&d, deployRawCols{tgt: tgtRaw, img: imgRaw, run: runRaw, str: strRaw, ph: phRaw, fail: failRaw, rb: rbRaw, req: reqRaw})
}

type deployRawCols struct {
	tgt, img, run, str, ph, fail, rb, req []byte
}

func unmarshalDeployJSON(d *contracts.ApplicationDeployment, r deployRawCols) error {
	if err := errors.Join(decodeJSON(r.tgt, &d.Target), decodeJSON(r.img, &d.Image), decodeJSON(r.run, &d.Runtime), decodeJSON(r.str, &d.Strategy), decodeJSON(r.ph, &d.Phases)); err != nil {
		return err
	}
	if len(r.fail) > 2 && string(r.fail) != "null" {
		var f contracts.DeploymentFailure
		if err := decodeJSON(r.fail, &f); err != nil {
			return err
		}
		d.Failure = &f
	}
	if len(r.rb) > 2 && string(r.rb) != "null" {
		var rb contracts.RollbackInfo
		if err := decodeJSON(r.rb, &rb); err != nil {
			return err
		}
		d.Rollback = &rb
	}
	if len(r.req) > 2 && string(r.req) != "null" {
		var a contracts.ActorRef
		if err := decodeJSON(r.req, &a); err != nil {
			return err
		}
		d.RequestedBy = &a
	}
	return nil
}

func scanComposeRow(row appRowScanner) (contracts.ComposeProject, error) {
	var p contracts.ComposeProject
	var fileRaw, svcRaw, opRaw []byte
	var updatedAt sql.NullTime
	err := row.Scan(
		&p.TenantID, &p.ID, &p.Name, &p.HostID, &p.AppID, &p.Environment, &p.Status,
		&fileRaw, &svcRaw, &p.Revision, &opRaw, &p.Version, &p.CreatedAt, &updatedAt,
	)
	if err != nil {
		return p, err
	}
	p.UpdatedAt = nullTimePtr(updatedAt)
	if err := errors.Join(decodeJSON(fileRaw, &p.File), decodeJSON(svcRaw, &p.Services)); err != nil {
		return p, err
	}
	if len(opRaw) > 2 && string(opRaw) != "null" {
		var op contracts.AsyncOperation
		if err := decodeJSON(opRaw, &op); err != nil {
			return p, err
		}
		p.LastOperation = &op
	}
	return p, nil
}
