/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IAC PROGRAM CATALOG & PROJECT POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Implements cloud connection, module, template, project, and environment persistence
    with tenant-scoped FORCE RLS transactions and atomic outbox writes.
 2. Invariants:
    - Zero inline SQL; every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func insertProgOutbox(ctx context.Context, tx *sql.Tx, tenantID string, evt ports.ProgramOutboxEvent, at time.Time) error {
	if evt.ID == "" || evt.EventType == "" {
		return nil
	}
	return instrument.SpanWithDepth(ctx, contracts.SpanOutboxAppend, instrument.D3, func(ctx context.Context) error {
		b, err := json.Marshal(evt.Payload)
		if err != nil {
			return instrument.FromExternal(err)
		}
		trace, err := json.Marshal(stampTrace(ctx, nil))
		if err != nil {
			return instrument.FromExternal(err)
		}
		_, err = tx.ExecContext(ctx, queries.InsertProgramOutboxSQL, tenantID, evt.ID, evt.AggregateID, evt.EventType, string(b), at, string(trace))
		return mapProgSQLError(err)
	}, attribute.String(contracts.AttrEventType, evt.EventType), attribute.String(contracts.AttrEventID, evt.ID))
}

func decodeColumn(raw []byte, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return instrument.FromExternal(json.Unmarshal(raw, dst))
}

func mapProgSQLError(err error) error {
	if err == nil {
		return nil
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		if pqErr.Code == "23505" {
			return sharederrors.NewDuplicateResourceError(pqErr.Message, "")
		}
		if pqErr.Code == "23503" {
			return sharederrors.NewNotFoundError("referenced resource not found")
		}
		if pqErr.Code == "23514" || pqErr.Code == "23502" {
			return sharederrors.NewValidationError(pqErr.Message)
		}
	}
	return sharederrors.NewInternalError(err.Error())
}

func progMarshal(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	b, err := json.Marshal(v)
	if err != nil || string(b) == "null" {
		return fallback
	}
	return string(b)
}

func (a *PostgresRepositoryAdapter) CreateConnection(ctx context.Context, c contracts.CloudConnection, evt ports.ProgramOutboxEvent) (contracts.CloudConnection, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertCloudConnections, c.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertCloudConnSQL,
			c.TenantID, c.ConnectionID, c.Name, c.Provider, c.AuthType, c.Status,
			c.AccountID, c.RoleARN, c.ExternalIDReference, c.ProjectID, c.ServiceAccount, c.CredentialReference,
			c.DefaultRegion, progMarshal(c.AllowedRegions, "[]"), progMarshal(c.Identity, "null"),
			c.Version, c.CreatedAt, c.UpdatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, c.TenantID, evt, c.CreatedAt)
	})
	return c, err
}

func (a *PostgresRepositoryAdapter) GetConnection(ctx context.Context, tenantID, connID string) (contracts.CloudConnection, error) {
	var out contracts.CloudConnection
	err := a.inTx(ctx, contracts.SpanDBSelectCloudConnections, tenantID, func(tx *sql.Tx) error {
		c, sErr := scanConnRow(tx.QueryRowContext(ctx, queries.SelectCloudConnSQL, tenantID, connID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("cloud connection not found")
		}
		if sErr != nil {
			return mapProgSQLError(sErr)
		}
		out = c
		return nil
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListConnections(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.CloudConnection, error) {
	items := []contracts.CloudConnection{}
	err := a.inTx(ctx, contracts.SpanDBSelectCloudConnections, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListCloudConnsSQL, tenantID, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			c, sErr := scanConnRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, c)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) UpdateConnection(ctx context.Context, c contracts.CloudConnection, expectedVer int64, evt ports.ProgramOutboxEvent) (contracts.CloudConnection, error) {
	err := a.inTx(ctx, contracts.SpanDBUpdateCloudConnections, c.TenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.UpdateCloudConnSQL,
			c.TenantID, c.ConnectionID, expectedVer, c.Name, c.DefaultRegion, progMarshal(c.AllowedRegions, "[]"),
			c.RoleARN, c.ExternalIDReference, c.ServiceAccount, c.CredentialReference,
			c.Status, progMarshal(c.Identity, "null"), c.UpdatedAt).Scan(&c.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return sharederrors.NewPreconditionFailedError("If-Match version mismatch")
		}
		if err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, c.TenantID, evt, c.UpdatedAt)
	})
	return c, err
}

func (a *PostgresRepositoryAdapter) ListModules(ctx context.Context, tenantID, provider, lastID string, limit int) ([]contracts.TerraformModuleRecord, error) {
	items := []contracts.TerraformModuleRecord{}
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformModules, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListModulesSQL, tenantID, provider, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			m, sErr := scanModRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, m)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) GetModule(ctx context.Context, tenantID, modID string) (contracts.TerraformModuleRecord, error) {
	var out contracts.TerraformModuleRecord
	err := a.inTx(ctx, contracts.SpanDBSelectTerraformModules, tenantID, func(tx *sql.Tx) error {
		m, sErr := scanModRow(tx.QueryRowContext(ctx, queries.SelectModuleSQL, tenantID, modID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("terraform module not found")
		}
		out = m
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListModuleVersions(ctx context.Context, tenantID, modID string) ([]contracts.TerraformModuleVersionRecord, error) {
	mod, err := a.GetModule(ctx, tenantID, modID)
	if err != nil {
		return nil, err
	}
	return []contracts.TerraformModuleVersionRecord{{
		ModuleID: mod.ModuleID, Version: mod.LatestVersion, Status: mod.Status, CreatedAt: mod.CreatedAt,
	}}, nil
}

func (a *PostgresRepositoryAdapter) CreateTemplate(ctx context.Context, tpl contracts.InfrastructureTemplate, ver contracts.TemplateVersionRecord, evt ports.ProgramOutboxEvent) (contracts.InfrastructureTemplate, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertInfrastructureTemplates, tpl.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertTemplateSQL,
			tpl.TenantID, tpl.TemplateID, tpl.TenantScope, tpl.Name, tpl.DisplayName, tpl.Description,
			tpl.Provider, tpl.Kind, tpl.ModuleID, tpl.DefaultVersion, tpl.LatestVersion, tpl.Status,
			progMarshal(tpl.Labels, "[]"), progMarshal(ver.Inputs, "[]"), progMarshal(ver.Outputs, "[]"),
			ver.TerraformRequiredVersion, progMarshal(ver.ProviderRequirements, "{}"),
			tpl.Version, tpl.CreatedAt, tpl.UpdatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, tpl.TenantID, evt, tpl.CreatedAt)
	})
	return tpl, err
}

func (a *PostgresRepositoryAdapter) ListTemplates(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.InfrastructureTemplate, error) {
	items := []contracts.InfrastructureTemplate{}
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureTemplates, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListTemplatesSQL, tenantID, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			it, sErr := scanTemplateRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, it)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) GetTemplate(ctx context.Context, tenantID, tplID string) (contracts.InfrastructureTemplate, error) {
	var out contracts.InfrastructureTemplate
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureTemplates, tenantID, func(tx *sql.Tx) error {
		it, sErr := scanTemplateRow(tx.QueryRowContext(ctx, queries.SelectTemplateSQL, tenantID, tplID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("infrastructure template not found")
		}
		out = it
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) UpdateTemplate(ctx context.Context, tpl contracts.InfrastructureTemplate, expectedVer int64, evt ports.ProgramOutboxEvent) (contracts.InfrastructureTemplate, error) {
	err := a.inTx(ctx, contracts.SpanDBUpdateInfrastructureTemplates, tpl.TenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.UpdateTemplateSQL,
			tpl.TenantID, tpl.TemplateID, expectedVer, tpl.DisplayName, tpl.Description,
			tpl.Status, tpl.DefaultVersion, progMarshal(tpl.Labels, "[]"), tpl.UpdatedAt).Scan(&tpl.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return sharederrors.NewPreconditionFailedError("If-Match version mismatch")
		}
		if err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, tpl.TenantID, evt, tpl.UpdatedAt)
	})
	return tpl, err
}

func (a *PostgresRepositoryAdapter) ListTemplateVersions(ctx context.Context, tenantID, tplID string) ([]contracts.TemplateVersionRecord, error) {
	tpl, err := a.GetTemplate(ctx, tenantID, tplID)
	if err != nil {
		return nil, err
	}
	return []contracts.TemplateVersionRecord{{
		TenantID: tpl.TenantID, TemplateID: tpl.TemplateID, Version: tpl.DefaultVersion,
		Status: "PUBLISHED", ModuleID: tpl.ModuleID, ModuleVersion: tpl.DefaultVersion,
		TerraformRequiredVersion: ">= 1.5.0", ProviderRequirements: map[string]any{},
		Inputs: []any{}, Outputs: []any{}, CreatedAt: tpl.CreatedAt,
	}}, nil
}

func (a *PostgresRepositoryAdapter) CreateProject(ctx context.Context, p contracts.InfrastructureProject, evt ports.ProgramOutboxEvent) (contracts.InfrastructureProject, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertInfrastructureProjects, p.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertInfraProjectSQL,
			p.TenantID, p.ProjectID, p.Name, p.Slug, p.Description, p.OwnerTeam, p.CostCenter,
			p.Status, progMarshal(p.Labels, "[]"), p.Version, p.CreatedAt, p.UpdatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, p.TenantID, evt, p.CreatedAt)
	})
	return p, err
}

func (a *PostgresRepositoryAdapter) ListProjects(ctx context.Context, tenantID, status, lastID string, limit int) ([]contracts.InfrastructureProject, error) {
	items := []contracts.InfrastructureProject{}
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureProjects, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListInfraProjectsSQL, tenantID, status, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			p, sErr := scanProjectRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, p)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) GetProject(ctx context.Context, tenantID, projID string) (contracts.InfrastructureProject, error) {
	var out contracts.InfrastructureProject
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureProjects, tenantID, func(tx *sql.Tx) error {
		p, sErr := scanProjectRow(tx.QueryRowContext(ctx, queries.SelectInfraProjectSQL, tenantID, projID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("infrastructure project not found")
		}
		out = p
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) UpdateProject(ctx context.Context, p contracts.InfrastructureProject, expectedVer int64, evt ports.ProgramOutboxEvent) (contracts.InfrastructureProject, error) {
	err := a.inTx(ctx, contracts.SpanDBUpdateInfrastructureProjects, p.TenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.UpdateInfraProjectSQL,
			p.TenantID, p.ProjectID, expectedVer, p.Name, p.Description, p.OwnerTeam, p.CostCenter,
			p.Status, progMarshal(p.Labels, "[]"), p.ArchivedAt, p.UpdatedAt).Scan(&p.Version)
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

func (a *PostgresRepositoryAdapter) CreateEnvironment(ctx context.Context, e contracts.InfrastructureEnvironment, evt ports.ProgramOutboxEvent) (contracts.InfrastructureEnvironment, error) {
	err := a.inTx(ctx, contracts.SpanDBInsertInfrastructureEnvironments, e.TenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertInfraEnvSQL,
			e.TenantID, e.EnvironmentID, e.ProjectID, e.Name, e.Tier, e.ConnectionID,
			e.DefaultRegion, e.ApprovalsRequired, e.EnvironmentManagementUID, e.Version, e.CreatedAt, e.UpdatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, e.TenantID, evt, e.CreatedAt)
	})
	return e, err
}

func (a *PostgresRepositoryAdapter) GetEnvironment(ctx context.Context, tenantID, envID string) (contracts.InfrastructureEnvironment, error) {
	var out contracts.InfrastructureEnvironment
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureEnvironments, tenantID, func(tx *sql.Tx) error {
		e, sErr := scanEnvRow(tx.QueryRowContext(ctx, queries.SelectInfraEnvSQL, tenantID, envID))
		if errors.Is(sErr, sql.ErrNoRows) {
			return sharederrors.NewNotFoundError("infrastructure environment not found")
		}
		out = e
		return mapProgSQLError(sErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListEnvironments(ctx context.Context, tenantID, projID, lastID string, limit int) ([]contracts.InfrastructureEnvironment, error) {
	items := []contracts.InfrastructureEnvironment{}
	err := a.inTx(ctx, contracts.SpanDBSelectInfrastructureEnvironments, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListInfraEnvsSQL, tenantID, projID, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			it, sErr := scanEnvRow(rows)
			if sErr != nil {
				return mapProgSQLError(sErr)
			}
			items = append(items, it)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

type progScanner interface {
	Scan(dest ...any) error
}

func scanConnRow(row progScanner) (contracts.CloudConnection, error) {
	var c contracts.CloudConnection
	var regRaw, idRaw []byte
	if err := row.Scan(
		&c.TenantID, &c.ConnectionID, &c.Name, &c.Provider, &c.AuthType, &c.Status,
		&c.AccountID, &c.RoleARN, &c.ExternalIDReference, &c.ProjectID, &c.ServiceAccount, &c.CredentialReference,
		&c.DefaultRegion, &regRaw, &idRaw, &c.Version, &c.CreatedAt, &c.UpdatedAt,
	); err != nil {
		return c, err
	}
	if err := decodeColumn(regRaw, &c.AllowedRegions); err != nil {
		return c, err
	}
	if len(idRaw) > 2 && string(idRaw) != "null" {
		var iv contracts.CloudIdentityView
		if json.Unmarshal(idRaw, &iv) == nil {
			c.Identity = &iv
		}
	}
	return c, nil
}

func scanModRow(row progScanner) (contracts.TerraformModuleRecord, error) {
	var m contracts.TerraformModuleRecord
	err := row.Scan(&m.TenantID, &m.ModuleID, &m.Name, &m.Provider, &m.Kind, &m.Source, &m.Description, &m.Status, &m.LatestVersion, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

func scanTemplateRow(row progScanner) (contracts.InfrastructureTemplate, error) {
	var t contracts.InfrastructureTemplate
	var lblRaw []byte
	if err := row.Scan(
		&t.TenantID, &t.TemplateID, &t.TenantScope, &t.Name, &t.DisplayName, &t.Description,
		&t.Provider, &t.Kind, &t.ModuleID, &t.Status, &t.DefaultVersion, &t.LatestVersion,
		&lblRaw, &t.Version, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return t, err
	}
	t.Labels = []string{}
	if err := decodeColumn(lblRaw, &t.Labels); err != nil {
		return t, err
	}
	return t, nil
}

func scanProjectRow(row progScanner) (contracts.InfrastructureProject, error) {
	var p contracts.InfrastructureProject
	var lblRaw []byte
	var arch sql.NullTime
	if err := row.Scan(&p.TenantID, &p.ProjectID, &p.Name, &p.Slug, &p.Description, &p.OwnerTeam, &p.CostCenter, &p.Status, &lblRaw, &p.Version, &p.CreatedAt, &p.UpdatedAt, &arch); err != nil {
		return p, err
	}
	p.Labels = []string{}
	if err := decodeColumn(lblRaw, &p.Labels); err != nil {
		return p, err
	}
	if arch.Valid {
		t := arch.Time.UTC()
		p.ArchivedAt = &t
	}
	return p, nil
}

func scanEnvRow(row progScanner) (contracts.InfrastructureEnvironment, error) {
	var e contracts.InfrastructureEnvironment
	err := row.Scan(&e.TenantID, &e.EnvironmentID, &e.ProjectID, &e.Name, &e.Tier, &e.ConnectionID, &e.DefaultRegion, &e.ApprovalsRequired, &e.EnvironmentManagementUID, &e.Version, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}
