/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM WORKSPACES, PLANS & RUNS POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements workspace, variable, plan, run, drift report, and infrastructure target persistence.
 2. Invariants:
    - Zero inline SQL; every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/queries"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (a *PostgresRepositoryAdapter) CreateWorkspace(ctx context.Context, ws contracts.TerraformWorkspace, evt ports.ProgramOutboxEvent) (contracts.TerraformWorkspace, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertTerraformWorkspaces, ws.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertTFWorkspaceSQL,
			ws.TenantID, ws.WorkspaceID, ws.ProjectID, ws.EnvironmentID, ws.Name,
			ws.TemplateID, ws.TemplateVersion, ws.RepositoryID, ws.Ref, ws.WorkingDir,
			ws.ConnectionID, ws.Provider, ws.Region, ws.Status, ws.ConfigurationVersionID,
			ws.StateVersion, ws.ReconcileRequired, progMarshal(ws.DriftDetection, "{}"),
			ws.TerraformVersion, progMarshal(ws.Labels, "[]"), ws.Version, ws.CreatedAt, ws.UpdatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, ws.TenantID, evt, ws.CreatedAt)
	})
	return ws, err
}

func (a *PostgresRepositoryAdapter) GetWorkspace(ctx context.Context, tenantID, wsID string) (contracts.TerraformWorkspace, error) {
	var out contracts.TerraformWorkspace
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformWorkspaces, tenantID, func(tx *sql.Tx) error {
		ws, sErr := scanWSRow(tx.QueryRowContext(ctx, queries.SelectTFWorkspaceSQL, tenantID, wsID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("terraform workspace not found")
		}
		out = ws
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListWorkspaces(ctx context.Context, tenantID string, f contracts.WorkspaceListFilter) ([]contracts.TerraformWorkspace, error) {
	items := []contracts.TerraformWorkspace{}
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformWorkspaces, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListTFWorkspacesSQL, tenantID, f.ProjectID, f.EnvironmentID, f.LastID, f.Limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			ws, sErr := scanWSRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, ws)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) UpdateWorkspace(ctx context.Context, ws contracts.TerraformWorkspace, expectedVer int64, evt ports.ProgramOutboxEvent) (contracts.TerraformWorkspace, error) {
	err := a.inTx(ctx, contracts.SpanDBUpdateTerraformWorkspaces, ws.TenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.UpdateTFWorkspaceSQL,
			ws.TenantID, ws.WorkspaceID, expectedVer, ws.TemplateVersion, ws.RepositoryID, ws.Ref, ws.WorkingDir,
			ws.Status, ws.ActiveRunID, ws.ConfigurationVersionID, ws.CurrentPlanID, ws.ReconcileRequired,
			progMarshal(ws.DriftDetection, "{}"), progMarshal(ws.Labels, "[]"), ws.ArchivedAt, ws.UpdatedAt).Scan(&ws.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return sharederrors.NewPreconditionFailedError("If-Match version mismatch")
		}
		if err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, ws.TenantID, evt, ws.UpdatedAt)
	})
	return ws, err
}

func (a *PostgresRepositoryAdapter) ListWorkspaceVariables(ctx context.Context, tenantID, wsID string) ([]contracts.WorkspaceVariable, error) {
	vars := []contracts.WorkspaceVariable{}
	err := a.inTx(ctx, contracts.SpanDBSelectWorkspaceVariables, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.SelectWorkspaceVarsSQL, tenantID, wsID)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var v contracts.WorkspaceVariable
			var secRef string
			if err := rows.Scan(&v.TenantID, &v.Key, &v.ValueType, &v.Sensitive, &v.Value, &secRef, &v.Description, &v.UpdatedAt, &v.UpdatedBy); err != nil {
				return mapProgSQLError(err)
			}
			v.ValueReferenceConfigured = secRef != ""
			if v.Sensitive {
				v.Value = ""
			}
			vars = append(vars, v)
		}
		return mapProgSQLError(rows.Err())
	})
	return vars, err
}

func (a *PostgresRepositoryAdapter) PutWorkspaceVariables(ctx context.Context, tenantID, wsID string, vars []contracts.WorkspaceVariable, evt ports.ProgramOutboxEvent) ([]contracts.WorkspaceVariable, error) {
	err := a.inTx(ctx, contracts.SpanDBUpsertWorkspaceVariables, tenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.DeleteWorkspaceVarsSQL, tenantID, wsID); err != nil {
			return mapProgSQLError(err)
		}
		for _, v := range vars {
			val := v.Value
			if v.Sensitive {
				val = ""
			}
			if _, err := tx.ExecContext(ctx, queries.InsertWorkspaceVarSQL,
				tenantID, wsID, v.Key, v.ValueType, v.Sensitive, val, "", v.Description, v.UpdatedAt, v.UpdatedBy); err != nil {
				return mapProgSQLError(err)
			}
		}
		return nil
	})
	return vars, err
}

func (a *PostgresRepositoryAdapter) DeleteWorkspaceVariable(ctx context.Context, tenantID, wsID, key string, evt ports.ProgramOutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBDeleteWorkspaceVariables, tenantID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.DeleteSingleWorkspaceVarSQL, tenantID, wsID, key)
		if err != nil {
			return mapProgSQLError(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return mapProgSQLError(err)
		}
		if n == 0 {
			return sharederrors.NewNotFoundError("workspace variable not found")
		}
		return nil
	})
}

func (a *PostgresRepositoryAdapter) CreatePlan(ctx context.Context, p contracts.TerraformPlan, changes []contracts.TerraformPlanChange, evt ports.ProgramOutboxEvent) (contracts.TerraformPlan, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertTerraformPlans, p.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertTFPlanSQL,
			p.TenantID, p.PlanID, p.RunID, p.WorkspaceID, p.ProjectID, p.Kind, p.Operation, p.Status,
			progMarshal(p.Summary, "{}"), progMarshal(changes, "[]"), p.ApprovalRequired,
			progMarshal(p.Approval, "{}"), progMarshal(p.PolicyCheck, "{}"), progMarshal(p.Bindings, "[]"),
			p.Destructive, progMarshal(p.CostEstimate, "null"), p.ExpiresAt, p.RequestedBy, p.Version, p.CreatedAt, p.UpdatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, p.TenantID, evt, p.CreatedAt)
	})
	return p, err
}

func (a *PostgresRepositoryAdapter) GetPlan(ctx context.Context, tenantID, planID string) (contracts.TerraformPlan, error) {
	var out contracts.TerraformPlan
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformPlans, tenantID, func(tx *sql.Tx) error {
		p, _, sErr := scanPlanRowWithChanges(tx.QueryRowContext(ctx, queries.SelectTFPlanSQL, tenantID, planID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("terraform plan not found")
		}
		out = p
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListPlanChanges(ctx context.Context, tenantID, planID string) ([]contracts.TerraformPlanChange, error) {
	var out []contracts.TerraformPlanChange
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformPlans, tenantID, func(tx *sql.Tx) error {
		_, ch, sErr := scanPlanRowWithChanges(tx.QueryRowContext(ctx, queries.SelectTFPlanSQL, tenantID, planID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("terraform plan not found")
		}
		out = ch
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) UpdatePlan(ctx context.Context, p contracts.TerraformPlan, expectedVer int64, evt ports.ProgramOutboxEvent) (contracts.TerraformPlan, error) {
	err := a.inTx(ctx, contracts.SpanDBUpdateTerraformPlans, p.TenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.UpdateTFPlanSQL,
			p.TenantID, p.PlanID, expectedVer, p.Status, progMarshal(p.Approval, "{}"),
			progMarshal(p.PolicyCheck, "{}"), p.AppliedRunID, p.UpdatedAt).Scan(&p.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return sharederrors.NewPreconditionFailedError("If-Match version mismatch")
		}
		if err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, p.TenantID, evt, p.UpdatedAt)
	})
	return p, err
}

func (a *PostgresRepositoryAdapter) CreateProgramRun(ctx context.Context, r contracts.TerraformProgramRun, evt ports.ProgramOutboxEvent) (contracts.TerraformProgramRun, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertTerraformProgramRuns, r.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertProgRunSQL,
			r.TenantID, r.RunID, r.WorkspaceID, r.ProjectID, r.Type, r.Status, r.PlanID,
			r.ConfigurationVersionID, r.Trigger, r.InitiatedBy, r.Attempt, r.RetryOfRunID, r.QueuedAt, r.Version); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, r.TenantID, evt, r.QueuedAt)
	})
	return r, err
}

func (a *PostgresRepositoryAdapter) GetProgramRun(ctx context.Context, tenantID, runID string) (contracts.TerraformProgramRun, error) {
	var out contracts.TerraformProgramRun
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformProgramRuns, tenantID, func(tx *sql.Tx) error {
		r, sErr := scanProgRunRow(tx.QueryRowContext(ctx, queries.SelectProgRunSQL, tenantID, runID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("terraform run not found")
		}
		out = r
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListProjectRuns(ctx context.Context, tenantID, projID string) ([]contracts.TerraformProgramRun, error) {
	items := []contracts.TerraformProgramRun{}
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformProgramRuns, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListProjectRunsSQL, tenantID, projID)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			r, sErr := scanProgRunRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, r)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func execUnfinished(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return sharederrors.NewConflictError("run is already finished")
}

func (a *PostgresRepositoryAdapter) UpdateProgramRun(ctx context.Context, r contracts.TerraformProgramRun, evt ports.ProgramOutboxEvent) (contracts.TerraformProgramRun, error) {
	err := a.inTx(ctx, contracts.SpanDBUpdateTerraformProgramRuns, r.TenantID, func(tx *sql.Tx) error {
		if err := execUnfinished(ctx, tx, queries.UpdateProgRunSQL, r.TenantID, r.RunID, r.Status, r.CancelRequestedAt, r.FinishedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, r.TenantID, evt, r.QueuedAt)
	})
	return r, err
}

func (a *PostgresRepositoryAdapter) CreateDriftReport(ctx context.Context, rep contracts.DriftReportRecord, evt ports.ProgramOutboxEvent) (contracts.DriftReportRecord, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertDriftReports, rep.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertDriftReportSQL,
			rep.TenantID, rep.ReportID, rep.WorkspaceID, rep.ProjectID, rep.RunID, rep.Status,
			rep.DetectedAt, rep.DriftedResourceCount, progMarshal(rep.Items, "[]"), rep.Version); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, rep.TenantID, evt, rep.DetectedAt)
	})
	return rep, err
}

func (a *PostgresRepositoryAdapter) GetDriftReport(ctx context.Context, tenantID, reportID string) (contracts.DriftReportRecord, error) {
	var out contracts.DriftReportRecord
	err := a.inTx(ctx, contracts.SpanDBSelectDriftReports, tenantID, func(tx *sql.Tx) error {
		rep, sErr := scanDriftRow(tx.QueryRowContext(ctx, queries.SelectDriftReportSQL, tenantID, reportID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("drift report not found")
		}
		out = rep
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListDriftReports(ctx context.Context, tenantID, wsID, lastID string, limit int) ([]contracts.DriftReportRecord, error) {
	items := []contracts.DriftReportRecord{}
	err := a.inTx(ctx, contracts.SpanDBSelectDriftReports, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListDriftReportsSQL, tenantID, wsID, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			it, sErr := scanDriftRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, it)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) CreateInfraTarget(ctx context.Context, tgt contracts.InfrastructureTarget, evt ports.ProgramOutboxEvent) (contracts.InfrastructureTarget, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertInfrastructureTargets, tgt.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertInfraTargetSQL,
			tgt.TenantID, tgt.TargetID, tgt.AppID, tgt.EnvironmentID, tgt.ProjectID, tgt.Provider,
			tgt.TargetType, tgt.ResourceID, tgt.ClusterID, tgt.Namespace, tgt.IsDefault,
			tgt.CreatedBy, tgt.Version, tgt.CreatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, tgt.TenantID, evt, tgt.CreatedAt)
	})
	return tgt, err
}

func (a *PostgresRepositoryAdapter) GetInfraTarget(ctx context.Context, tenantID, appID, targetID string) (contracts.InfrastructureTarget, error) {
	var out contracts.InfrastructureTarget
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureTargets, tenantID, func(tx *sql.Tx) error {
		tgt, sErr := scanTargetRow(tx.QueryRowContext(ctx, queries.SelectInfraTargetSQL, tenantID, appID, targetID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("infrastructure target not found")
		}
		out = tgt
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListInfraTargets(ctx context.Context, tenantID, appID, lastID string, limit int) ([]contracts.InfrastructureTarget, error) {
	items := []contracts.InfrastructureTarget{}
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureTargets, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListInfraTargetsSQL, tenantID, appID, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			it, sErr := scanTargetRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, it)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) DeleteInfraTarget(ctx context.Context, in ports.DeleteInfraTargetInput) error {
	return a.inTx(ctx, contracts.SpanDBDeleteInfrastructureTargets, in.TenantID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.DeleteInfraTargetSQL, in.TenantID, in.AppID, in.TargetID, in.ExpectedVer)
		if err != nil {
			return mapProgSQLError(err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return mapProgSQLError(err)
		}
		if n == 0 {
			return sharederrors.NewPreconditionFailedError("If-Match version mismatch")
		}
		return nil
	})
}

func scanWSRow(row progScanner) (contracts.TerraformWorkspace, error) {
	var ws contracts.TerraformWorkspace
	var ddRaw, lblRaw []byte
	var arch sql.NullTime
	if err := row.Scan(
		&ws.TenantID, &ws.WorkspaceID, &ws.ProjectID, &ws.EnvironmentID, &ws.Name,
		&ws.TemplateID, &ws.TemplateVersion, &ws.RepositoryID, &ws.Ref, &ws.WorkingDir,
		&ws.ConnectionID, &ws.Provider, &ws.Region, &ws.Status, &ws.ActiveRunID,
		&ws.ConfigurationVersionID, &ws.StateVersion, &ws.CurrentPlanID, &ws.ReconcileRequired,
		&ddRaw, &ws.TerraformVersion, &lblRaw, &ws.Version, &ws.CreatedAt, &ws.UpdatedAt, &arch,
	); err != nil {
		return ws, err
	}
	if err := decodeColumn(ddRaw, &ws.DriftDetection); err != nil {
		return ws, err
	}
	ws.Labels = []string{}
	if err := decodeColumn(lblRaw, &ws.Labels); err != nil {
		return ws, err
	}
	if arch.Valid {
		t := arch.Time.UTC()
		ws.ArchivedAt = &t
	}
	return ws, nil
}

func scanPlanRowWithChanges(row progScanner) (contracts.TerraformPlan, []contracts.TerraformPlanChange, error) {
	var p contracts.TerraformPlan
	var sumRaw, chRaw, appRaw, polRaw, bindRaw, costRaw []byte
	if err := row.Scan(
		&p.TenantID, &p.PlanID, &p.RunID, &p.WorkspaceID, &p.ProjectID, &p.Kind, &p.Operation, &p.Status,
		&sumRaw, &chRaw, &p.ApprovalRequired, &appRaw, &polRaw, &bindRaw, &p.Destructive, &costRaw,
		&p.ExpiresAt, &p.SupersededByPlanID, &p.AppliedRunID, &p.RequestedBy, &p.Version, &p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return p, nil, err
	}
	raws := [][]byte{sumRaw, appRaw, polRaw, bindRaw}
	for n, out := range []any{&p.Summary, &p.Approval, &p.PolicyCheck, &p.Bindings} {
		if err := decodeColumn(raws[n], out); err != nil {
			return p, nil, err
		}
	}
	if len(costRaw) > 2 && string(costRaw) != "null" {
		if err := decodeColumn(costRaw, &p.CostEstimate); err != nil {
			return p, nil, err
		}
	}
	var ch []contracts.TerraformPlanChange
	if err := decodeColumn(chRaw, &ch); err != nil {
		return p, nil, err
	}
	return p, ch, nil
}

func scanProgRunRow(row progScanner) (contracts.TerraformProgramRun, error) {
	var r contracts.TerraformProgramRun
	var sb, sa sql.NullInt32
	var failRaw []byte
	var st, fin, cr sql.NullTime
	if err := row.Scan(
		&r.TenantID, &r.RunID, &r.WorkspaceID, &r.ProjectID, &r.Type, &r.Status, &r.PlanID, &r.ConfigurationVersionID,
		&sb, &sa, &r.Trigger, &r.InitiatedBy, &r.Attempt, &r.RetryOfRunID, &failRaw, &r.AppliedResourceCount, &r.FailedResourceCount,
		&r.QueuedAt, &st, &fin, &cr, &r.Version,
	); err != nil {
		return r, err
	}
	assignNullableInt(&r.StateVersionBefore, sb)
	assignNullableInt(&r.StateVersionAfter, sa)
	assignNullableTime(&r.StartedAt, st)
	assignNullableTime(&r.FinishedAt, fin)
	assignNullableTime(&r.CancelRequestedAt, cr)
	return r, nil
}

func assignNullableInt(dst **int, n sql.NullInt32) {
	if n.Valid {
		v := int(n.Int32)
		*dst = &v
	}
}

func assignNullableTime(dst **time.Time, n sql.NullTime) {
	if n.Valid {
		t := n.Time.UTC()
		*dst = &t
	}
}

func scanDriftRow(row progScanner) (contracts.DriftReportRecord, error) {
	var rep contracts.DriftReportRecord
	var itemsRaw []byte
	var recAt sql.NullTime
	if err := row.Scan(&rep.TenantID, &rep.ReportID, &rep.WorkspaceID, &rep.ProjectID, &rep.RunID, &rep.Status, &rep.DetectedAt, &rep.DriftedResourceCount, &itemsRaw, &rep.ReconcilePlanID, &recAt, &rep.Version); err != nil {
		return rep, err
	}
	rep.Items = []any{}
	if err := decodeColumn(itemsRaw, &rep.Items); err != nil {
		return rep, err
	}
	assignNullableTime(&rep.ReconciledAt, recAt)
	return rep, nil
}

func scanTargetRow(row progScanner) (contracts.InfrastructureTarget, error) {
	var t contracts.InfrastructureTarget
	err := row.Scan(&t.TenantID, &t.TargetID, &t.AppID, &t.EnvironmentID, &t.ProjectID, &t.Provider, &t.TargetType, &t.ResourceID, &t.ClusterID, &t.Namespace, &t.IsDefault, &t.CreatedBy, &t.Version, &t.CreatedAt)
	return t, err
}
