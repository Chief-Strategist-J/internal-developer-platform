/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES TEMPLATE REPOSITORY ADAPTER (D-01, D-07, OB-03)

 1. Role:
    - Implements TemplateRepositoryPort against PostgreSQL schema service_templates.
    - Sets tenant/platform RLS context inside transactions, appends outbox events atomically,
    and maps SQLSTATE 23505 / sql.ErrNoRows into typed kernel.PortError values.
 2. Invariants:
    - Every query comes from internal/infrastructure/queries; every DB call opens a ClientSpan.
    - Zero comments below the package declaration; <= 30 lines and <= 5 params per function.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/service-templates/internal/contracts"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/ports"
	"internal-developer-platform/src/features/service-templates/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type PostgresTemplateRepositoryAdapter struct {
	db *sql.DB
}

var _ ports.TemplateRepositoryPort = (*PostgresTemplateRepositoryAdapter)(nil)

func NewPostgresTemplateRepositoryAdapter(db *sql.DB) *PostgresTemplateRepositoryAdapter {
	return &PostgresTemplateRepositoryAdapter{db: db}
}

type templateSpecBlob struct {
	AllowedGroups     []string                     `json:"allowedGroups"`
	OwnedPaths        []string                     `json:"ownedPaths"`
	PeerTemplatePaths []string                     `json:"peerTemplatePaths"`
	RequestedUnsafe   []string                     `json:"requestedUnsafe"`
	TemplateFiles     []contracts.RenderedFile     `json:"templateFiles"`
	ParameterSchema   []contracts.ParameterSpec    `json:"parameterSchema"`
	Fixtures          []contracts.TemplateFixture  `json:"fixtures"`
	GoldenPath        contracts.GoldenPathEvidence `json:"goldenPath"`
}

func (a *PostgresTemplateRepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	if a.db == nil {
		return instrument.NewError("PortErrorUnavailable", "postgres database connection is nil")
	}
	if strings.TrimSpace(tenantID) == "" {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: "tenant_id is required for RLS context"})
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{
		Schema:   "service_templates",
		Role:     "svc_service_templates",
		TenantID: tenantID,
	})
	if err != nil {
		return mapPGError("begin transaction", err)
	}
	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "transaction rollback failed", observability.String("error", rbErr.Error()))
		}
		return err
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return mapPGError("commit transaction", err)
	}
	return nil
}

func (a *PostgresTemplateRepositoryAdapter) UpsertTenantRef(ctx context.Context, tenantID string, status string, now time.Time) error {
	return instrument.ClientSpan(ctx, "db.service_templates.upsert_tenant_ref", func(c context.Context) error {
		return a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(c, queries.FlowUpsertTenantRef, tenantID, status, now)
			return mapPGError("upsert tenant ref", err)
		})
	}, attribute.String("tenant.id", tenantID))
}

func (a *PostgresTemplateRepositoryAdapter) SaveTemplateVersionWithOutbox(ctx context.Context, tpl contracts.TemplateVersion, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.service_templates.save_template", func(c context.Context) error {
		specBytes, err := marshalTemplateSpec(tpl)
		if err != nil {
			return instrument.NewError("PortErrorInternal", "marshal template spec failed", err)
		}
		return a.withTenantTx(c, tpl.TenantID, func(tx *sql.Tx) error {
			if err := execInsertTemplate(c, tx, tpl, string(specBytes)); err != nil {
				return mapPGError("insert template version", err)
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", tpl.TenantID), attribute.String("template.id", tpl.TemplateID))
}

func (a *PostgresTemplateRepositoryAdapter) GetTemplateVersionByID(ctx context.Context, tenantID string, id string) (*contracts.TemplateVersion, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.get_template", func(c context.Context) (*contracts.TemplateVersion, error) {
		var out *contracts.TemplateVersion
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			row := tx.QueryRowContext(c, queries.FlowSelectTemplateVersionByID, tenantID, id)
			rec, scanErr := scanTemplateVersion(row)
			if scanErr != nil {
				return mapPGError("select template version", scanErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("template.version_id", id))
}

func (a *PostgresTemplateRepositoryAdapter) ListTemplateVersions(ctx context.Context, filter contracts.TemplateFilter) ([]contracts.TemplateVersion, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.list_templates", func(c context.Context) ([]contracts.TemplateVersion, error) {
		out := make([]contracts.TemplateVersion, 0)
		err := a.withTenantTx(c, filter.TenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(c, queries.FlowListTemplateVersions, filter.TenantID, string(filter.Status), filter.Cursor, filter.Limit)
			if qErr != nil {
				return mapPGError("list template versions", qErr)
			}
			defer rows.Close()
			return collectTemplateRows(rows, &out)
		})
		return out, err
	}, attribute.String("tenant.id", filter.TenantID))
}

func collectTemplateRows(rows *sql.Rows, out *[]contracts.TemplateVersion) error {
	for rows.Next() {
		rec, err := scanTemplateVersion(rows)
		if err != nil {
			return mapPGError("scan template version", err)
		}
		*out = append(*out, rec)
	}
	return mapPGError("iterate template versions", rows.Err())
}

func (a *PostgresTemplateRepositoryAdapter) UpdateTemplateLifecycleWithOutbox(ctx context.Context, tpl contracts.TemplateVersion, expectedVer int64, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.service_templates.update_lifecycle", func(c context.Context) error {
		return a.withTenantTx(c, tpl.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateTemplateLifecycle, string(tpl.Status), tpl.UpdatedAt, tpl.TenantID, tpl.ID, expectedVer)
			if err != nil {
				return mapPGError("update template lifecycle", err)
			}
			if err := requireOneRowAffected(res, "template version conflict or not found"); err != nil {
				return err
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", tpl.TenantID), attribute.String("template.version_id", tpl.ID))
}

func (a *PostgresTemplateRepositoryAdapter) CreateScaffoldRequest(ctx context.Context, req contracts.ScaffoldRequest) error {
	return instrument.ClientSpan(ctx, "db.service_templates.create_scaffold", func(c context.Context) error {
		ansBytes, err := json.Marshal(req.Answers)
		if err != nil {
			return instrument.NewError("PortErrorInternal", "marshal answers failed", err)
		}
		return a.withTenantTx(c, req.TenantID, func(tx *sql.Tx) error {
			return execInsertScaffold(c, tx, req, string(ansBytes))
		})
	}, attribute.String("tenant.id", req.TenantID), attribute.String("service.name", req.ServiceName))
}

func (a *PostgresTemplateRepositoryAdapter) GetScaffoldRequestByID(ctx context.Context, tenantID string, id string) (*contracts.ScaffoldRequest, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.get_scaffold", func(c context.Context) (*contracts.ScaffoldRequest, error) {
		var out *contracts.ScaffoldRequest
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, scanErr := scanScaffoldRequest(tx.QueryRowContext(c, queries.FlowSelectScaffoldByID, tenantID, id))
			if scanErr != nil {
				return mapPGError("select scaffold request", scanErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("scaffold.id", id))
}

func (a *PostgresTemplateRepositoryAdapter) GetScaffoldRequestByIdempotency(ctx context.Context, tenantID string, key string) (*contracts.ScaffoldRequest, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.get_scaffold_idemp", func(c context.Context) (*contracts.ScaffoldRequest, error) {
		var out *contracts.ScaffoldRequest
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, scanErr := scanScaffoldRequest(tx.QueryRowContext(c, queries.FlowSelectScaffoldByIdempotency, tenantID, key))
			if stderrors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			if scanErr != nil {
				return mapPGError("select scaffold by idempotency", scanErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID))
}

func (a *PostgresTemplateRepositoryAdapter) ListExistingServiceNames(ctx context.Context, tenantID string) ([]string, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.list_service_names", func(c context.Context) ([]string, error) {
		names := make([]string, 0)
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(c, queries.FlowListExistingServiceNames, tenantID)
			if qErr != nil {
				return mapPGError("list service names", qErr)
			}
			defer rows.Close()
			return collectServiceNames(rows, &names)
		})
		return names, err
	}, attribute.String("tenant.id", tenantID))
}

func collectServiceNames(rows *sql.Rows, names *[]string) error {
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return mapPGError("scan service name", err)
		}
		*names = append(*names, name)
	}
	return mapPGError("iterate service names", rows.Err())
}

func (a *PostgresTemplateRepositoryAdapter) UpdateScaffoldProgress(ctx context.Context, req contracts.ScaffoldRequest, expectedVer int64) error {
	return instrument.ClientSpan(ctx, "db.service_templates.update_scaffold", func(c context.Context) error {
		return a.withTenantTx(c, req.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateScaffoldProgress,
				req.RepoURL, req.InitialCommitSHA, req.WorkloadRequestID,
				string(req.Status), req.FailureReason, req.UpdatedAt, req.TenantID, req.ID, expectedVer)
			if err != nil {
				return mapPGError("update scaffold progress", err)
			}
			return requireOneRowAffected(res, "scaffold update conflict or not found")
		})
	}, attribute.String("tenant.id", req.TenantID), attribute.String("scaffold.id", req.ID))
}

func (a *PostgresTemplateRepositoryAdapter) CompleteScaffoldWithLineageAndOutbox(ctx context.Context, req contracts.ScaffoldRequest, lineage contracts.ServiceLineage, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.service_templates.complete_scaffold", func(c context.Context) error {
		ansBytes, err := json.Marshal(lineage.Answers)
		if err != nil {
			return instrument.NewError("PortErrorInternal", "marshal lineage answers failed", err)
		}
		return a.withTenantTx(c, req.TenantID, func(tx *sql.Tx) error {
			res, uErr := tx.ExecContext(c, queries.FlowUpdateScaffoldProgress,
				req.RepoURL, req.InitialCommitSHA, req.WorkloadRequestID,
				string(req.Status), req.FailureReason, req.UpdatedAt, req.TenantID, req.ID, req.Version-1)
			if uErr != nil {
				return mapPGError("finalize scaffold progress", uErr)
			}
			if rErr := requireOneRowAffected(res, "scaffold completion conflict"); rErr != nil {
				return rErr
			}
			if lErr := execInsertLineage(c, tx, lineage, string(ansBytes)); lErr != nil {
				return mapPGError("insert lineage", lErr)
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", req.TenantID), attribute.String("service.name", req.ServiceName))
}

func (a *PostgresTemplateRepositoryAdapter) GetLineageByService(ctx context.Context, tenantID string, serviceName string) (*contracts.ServiceLineage, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.get_lineage", func(c context.Context) (*contracts.ServiceLineage, error) {
		var out *contracts.ServiceLineage
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, scanErr := scanLineage(tx.QueryRowContext(c, queries.FlowSelectLineageByService, tenantID, serviceName))
			if scanErr != nil {
				return mapPGError("select lineage", scanErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("service.name", serviceName))
}

func (a *PostgresTemplateRepositoryAdapter) ListLineageByTemplate(ctx context.Context, filter contracts.LineageFilter) ([]contracts.ServiceLineage, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.list_lineage", func(c context.Context) ([]contracts.ServiceLineage, error) {
		out := make([]contracts.ServiceLineage, 0)
		err := a.withTenantTx(c, filter.TenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(c, queries.FlowListLineageByTemplate, filter.TenantID, filter.TemplateID, filter.Cursor, filter.Limit)
			if qErr != nil {
				return mapPGError("list lineage", qErr)
			}
			defer rows.Close()
			return collectLineageRows(rows, &out)
		})
		return out, err
	}, attribute.String("tenant.id", filter.TenantID))
}

func collectLineageRows(rows *sql.Rows, out *[]contracts.ServiceLineage) error {
	for rows.Next() {
		rec, err := scanLineage(rows)
		if err != nil {
			return mapPGError("scan lineage", err)
		}
		*out = append(*out, rec)
	}
	return mapPGError("iterate lineage", rows.Err())
}

func (a *PostgresTemplateRepositoryAdapter) SaveUpgradePRWithOutbox(ctx context.Context, pr contracts.UpgradePR, lineage contracts.ServiceLineage, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.service_templates.save_upgrade_pr", func(c context.Context) error {
		conflictBytes, err := json.Marshal(pr.ConflictFiles)
		if err != nil {
			return instrument.NewError("PortErrorInternal", "marshal conflict files failed", err)
		}
		return a.withTenantTx(c, pr.TenantID, func(tx *sql.Tx) error {
			if err := execInsertUpgradePR(c, tx, pr, string(conflictBytes)); err != nil {
				return mapPGError("insert upgrade pr", err)
			}
			res, err := tx.ExecContext(c, queries.FlowUpdateLineageDrift, lineage.OffPath, lineage.ConflictStreak, lineage.UpdatedAt, lineage.TenantID, lineage.ID, lineage.Version)
			if err != nil {
				return mapPGError("update lineage drift", err)
			}
			if err := requireOneRowAffected(res, "lineage drift update conflict or not found"); err != nil {
				return err
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", pr.TenantID), attribute.String("service.name", pr.ServiceName))
}

func (a *PostgresTemplateRepositoryAdapter) GetUpgradePRByID(ctx context.Context, tenantID string, id string) (*contracts.UpgradePR, error) {
	return instrument.ClientSpanResult(ctx, "db.service_templates.get_upgrade_pr", func(c context.Context) (*contracts.UpgradePR, error) {
		var out *contracts.UpgradePR
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, scanErr := scanUpgradePR(tx.QueryRowContext(c, queries.FlowSelectUpgradePRByID, tenantID, id))
			if scanErr != nil {
				return mapPGError("select upgrade pr", scanErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("upgrade.id", id))
}

func (a *PostgresTemplateRepositoryAdapter) UpdateUpgradePRWithOutbox(ctx context.Context, pr contracts.UpgradePR, expectedVer int64, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.service_templates.update_upgrade_pr", func(c context.Context) error {
		return a.withTenantTx(c, pr.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateUpgradePR, pr.CIPassed, pr.PolicyPassed, string(pr.Status), pr.UpdatedAt, pr.TenantID, pr.ID, expectedVer)
			if err != nil {
				return mapPGError("update upgrade pr", err)
			}
			if err := requireOneRowAffected(res, "upgrade pr conflict or not found"); err != nil {
				return err
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", pr.TenantID), attribute.String("upgrade.id", pr.ID))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func marshalTemplateSpec(tpl contracts.TemplateVersion) ([]byte, error) {
	return json.Marshal(templateSpecBlob{
		AllowedGroups: tpl.AllowedGroups, OwnedPaths: tpl.OwnedPaths,
		PeerTemplatePaths: tpl.PeerTemplatePaths, RequestedUnsafe: tpl.RequestedUnsafe,
		TemplateFiles: tpl.TemplateFiles, ParameterSchema: tpl.ParameterSchema,
		Fixtures: tpl.Fixtures, GoldenPath: tpl.GoldenPathEvidence,
	})
}

func execInsertTemplate(ctx context.Context, tx *sql.Tx, tpl contracts.TemplateVersion, specJSON string) error {
	_, err := tx.ExecContext(ctx, queries.FlowInsertTemplateVersion,
		tpl.TenantID, tpl.ID, tpl.PublicID, tpl.TemplateID, tpl.Name, tpl.Runtime,
		string(tpl.Variant), tpl.SemVer, tpl.CommitSHA, tpl.TagSignature, tpl.SignedByKeyID,
		tpl.ReviewedByPlatform, tpl.ReviewedBySecurity, tpl.OwnerGroup, tpl.RepoURL,
		tpl.PolicySHA, string(tpl.Status), specJSON, tpl.Version, tpl.CreatedAt, tpl.UpdatedAt)
	return err
}

func execInsertScaffold(ctx context.Context, tx *sql.Tx, req contracts.ScaffoldRequest, ansJSON string) error {
	_, err := tx.ExecContext(ctx, queries.FlowInsertScaffoldRequest,
		req.TenantID, req.ID, req.PublicID, req.IdempotencyKey, req.TemplateVersionID,
		req.TemplateID, req.TemplateSemVer, req.TemplateSHA, req.ServiceName, req.Namespace,
		req.OwnerGroup, req.RequestedBy, req.CostCenter, req.RepoURL, req.InitialCommitSHA,
		req.WorkloadRequestID, string(req.Status), req.FailureReason, ansJSON,
		req.Version, req.CreatedAt, req.UpdatedAt)
	return mapPGError("insert scaffold request", err)
}

func execInsertLineage(ctx context.Context, tx *sql.Tx, l contracts.ServiceLineage, ansJSON string) error {
	_, err := tx.ExecContext(ctx, queries.FlowInsertServiceLineage,
		l.TenantID, l.ID, l.PublicID, l.ServiceName, l.Namespace, l.OwnerGroup,
		l.TemplateID, l.TemplateVersionID, l.TemplateVersion, l.TemplateCommitSHA,
		l.GeneratorVersion, l.ParametersDigest, l.RepoURL, l.BaseBranch, l.OffPath,
		l.ConflictStreak, ansJSON, l.ScaffoldedAt, l.Version, l.CreatedAt, l.UpdatedAt)
	return err
}

func execInsertUpgradePR(ctx context.Context, tx *sql.Tx, pr contracts.UpgradePR, conflictJSON string) error {
	_, err := tx.ExecContext(ctx, queries.FlowInsertUpgradePR,
		pr.TenantID, pr.ID, pr.PublicID, pr.LineageID, pr.ServiceName, pr.FromVersion,
		pr.ToVersion, string(pr.Class), pr.SLADeadline, pr.PRURL, pr.BranchName,
		pr.HasConflicts, conflictJSON, pr.CIPassed, pr.PolicyPassed, string(pr.Status),
		pr.Version, pr.CreatedAt, pr.UpdatedAt)
	return err
}

func execInsertOutbox(ctx context.Context, tx *sql.Tx, evt contracts.OutboxEvent) error {
	return instrument.SpanWithDepth(ctx, "service_templates.outbox.append", instrument.D3, func(c context.Context) error {
		_, err := tx.ExecContext(c, queries.FlowInsertOutboxEvent,
			evt.TenantID, evt.ID, evt.AggregateType, evt.AggregateID, evt.AggregateVersion,
			evt.EventType, evt.SchemaVersion, evt.PayloadJSON, evt.OccurredAt)
		if err == nil {
			instrument.AddEvent(c, "outbox.appended", attribute.String("event.type", evt.EventType), attribute.String("event.id", evt.ID))
		}
		return mapPGError("insert outbox event", err)
	}, attribute.String("event.type", evt.EventType), attribute.String("event.id", evt.ID))
}

func scanTemplateVersion(s rowScanner) (contracts.TemplateVersion, error) {
	var rec contracts.TemplateVersion
	var variantStr, statusStr, specRaw string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.TemplateID, &rec.Name, &rec.Runtime,
		&variantStr, &rec.SemVer, &rec.CommitSHA, &rec.TagSignature, &rec.SignedByKeyID,
		&rec.ReviewedByPlatform, &rec.ReviewedBySecurity, &rec.OwnerGroup, &rec.RepoURL,
		&rec.PolicySHA, &statusStr, &specRaw, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.Variant = contracts.TemplateVariant(variantStr)
	rec.Status = contracts.TemplateVersionStatus(statusStr)
	if uErr := applySpecBlob(&rec, specRaw); uErr != nil {
		return rec, uErr
	}
	return rec, nil
}

func applySpecBlob(rec *contracts.TemplateVersion, specRaw string) error {
	var blob templateSpecBlob
	if err := json.Unmarshal([]byte(specRaw), &blob); err != nil {
		return instrument.NewError("PortErrorInternal", "unmarshal template spec_json failed", err)
	}
	rec.AllowedGroups = blob.AllowedGroups
	rec.OwnedPaths = blob.OwnedPaths
	rec.PeerTemplatePaths = blob.PeerTemplatePaths
	rec.RequestedUnsafe = blob.RequestedUnsafe
	rec.TemplateFiles = blob.TemplateFiles
	rec.ParameterSchema = blob.ParameterSchema
	rec.Fixtures = blob.Fixtures
	rec.GoldenPathEvidence = blob.GoldenPath
	return nil
}

func scanScaffoldRequest(s rowScanner) (contracts.ScaffoldRequest, error) {
	var rec contracts.ScaffoldRequest
	var statusStr, ansRaw string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.IdempotencyKey, &rec.TemplateVersionID,
		&rec.TemplateID, &rec.TemplateSemVer, &rec.TemplateSHA, &rec.ServiceName, &rec.Namespace,
		&rec.OwnerGroup, &rec.RequestedBy, &rec.CostCenter, &rec.RepoURL, &rec.InitialCommitSHA,
		&rec.WorkloadRequestID, &statusStr, &rec.FailureReason, &ansRaw,
		&rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.Status = contracts.ScaffoldRequestStatus(statusStr)
	if uErr := json.Unmarshal([]byte(ansRaw), &rec.Answers); uErr != nil {
		return rec, instrument.NewError("PortErrorInternal", "unmarshal scaffold answers_json failed", uErr)
	}
	return rec, nil
}

func scanLineage(s rowScanner) (contracts.ServiceLineage, error) {
	var rec contracts.ServiceLineage
	var ansRaw string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.ServiceName, &rec.Namespace, &rec.OwnerGroup,
		&rec.TemplateID, &rec.TemplateVersionID, &rec.TemplateVersion, &rec.TemplateCommitSHA,
		&rec.GeneratorVersion, &rec.ParametersDigest, &rec.RepoURL, &rec.BaseBranch, &rec.OffPath,
		&rec.ConflictStreak, &ansRaw, &rec.ScaffoldedAt, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	if uErr := json.Unmarshal([]byte(ansRaw), &rec.Answers); uErr != nil {
		return rec, instrument.NewError("PortErrorInternal", "unmarshal lineage answers_json failed", uErr)
	}
	return rec, nil
}

func scanUpgradePR(s rowScanner) (contracts.UpgradePR, error) {
	var rec contracts.UpgradePR
	var classStr, statusStr, conflictRaw string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.LineageID, &rec.ServiceName, &rec.FromVersion,
		&rec.ToVersion, &classStr, &rec.SLADeadline, &rec.PRURL, &rec.BranchName,
		&rec.HasConflicts, &conflictRaw, &rec.CIPassed, &rec.PolicyPassed, &statusStr,
		&rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.Class = contracts.UpgradeClass(classStr)
	rec.Status = contracts.UpgradePRStatus(statusStr)
	if uErr := json.Unmarshal([]byte(conflictRaw), &rec.ConflictFiles); uErr != nil {
		return rec, instrument.NewError("PortErrorInternal", "unmarshal upgrade conflict_files_json failed", uErr)
	}
	return rec, nil
}

func requireOneRowAffected(res sql.Result, msg string) error {
	affected, err := res.RowsAffected()
	if err != nil {
		return mapPGError("rows affected", err)
	}
	if affected == 0 {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorConflict, Message: msg})
	}
	return nil
}

func mapPGError(op string, err error) error {
	if err == nil {
		return nil
	}
	if stderrors.Is(err, sql.ErrNoRows) {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorNotFound, Message: op + ": not found", Cause: err})
	}
	var pqErr *pq.Error
	if stderrors.As(err, &pqErr) && pqErr.Code == "23505" {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorConflict, Message: op + ": duplicate conflict", Cause: err})
	}
	var portErr *kernel.PortError
	if stderrors.As(err, &portErr) {
		return err
	}
	return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorInternal, Message: op, Cause: err})
}
