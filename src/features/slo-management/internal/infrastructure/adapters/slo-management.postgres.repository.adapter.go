/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES SLO MANAGEMENT REPOSITORY ADAPTER (DC-04, DC-61, DC-71..74, OB-03)

 1. Role:
    - Implements ports.SLORepositoryPort against PostgreSQL schema slo_management.
    - Sets tenant RLS context (app.current_tenant_id) inside every transaction, persists entity
    mutations atomically with slo_outbox_events, and checks RowsAffected on every mutable UPDATE.
 2. Invariants:
    - Zero inline SQL outside queries/; every DB call opens an OTel ClientSpan.
    - Checks every json.Marshal / json.Unmarshal error; zero swallowed errors.
    - Zero comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type PostgresSLORepositoryAdapter struct {
	db *sql.DB
}

var _ ports.SLORepositoryPort = (*PostgresSLORepositoryAdapter)(nil)

func NewPostgresSLORepositoryAdapter(db *sql.DB) *PostgresSLORepositoryAdapter {
	return &PostgresSLORepositoryAdapter{db: db}
}

func (a *PostgresSLORepositoryAdapter) withTenantTx(ctx context.Context, tenantID string, fn func(*sql.Tx) error) error {
	if a.db == nil {
		return instrument.NewError("PortErrorUnavailable", "postgres database connection is nil")
	}
	if strings.TrimSpace(tenantID) == "" {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: "tenant_id is required for RLS context"})
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{
		Schema:   "slo_management",
		Role:     "svc_slo_management",
		TenantID: tenantID,
	})
	if err != nil {
		return mapPGError("begin transaction", err)
	}
	if err := fn(tx); err != nil {
		return rollbackOnErr(tx, err)
	}
	if err := effect.Commit(ctx, tx); err != nil {
		return mapPGError("commit transaction", err)
	}
	return nil
}

func rollbackOnErr(tx *sql.Tx, cause error) error {
	if rbErr := tx.Rollback(); rbErr != nil && !stderrors.Is(rbErr, sql.ErrTxDone) {
		return fmt.Errorf("%w (rollback: %v)", cause, rbErr)
	}
	return cause
}

func (a *PostgresSLORepositoryAdapter) UpsertTenantRef(ctx context.Context, tenantID string, status string, now time.Time) error {
	return instrument.ClientSpan(ctx, "db.slo_management.upsert_tenant_ref", func(c context.Context) error {
		return a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(c, queries.FlowUpsertTenantRef, tenantID, status, now)
			return mapPGError("upsert tenant ref", err)
		})
	}, attribute.String("tenant.id", tenantID))
}

func (a *PostgresSLORepositoryAdapter) CreateSLODefinitionWithOutbox(ctx context.Context, slo contracts.SLODefinition, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.slo_management.create_slo", func(c context.Context) error {
		return a.withTenantTx(c, slo.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(c, queries.FlowEnsureTenantRef, slo.TenantID); err != nil {
				return mapPGError("ensure tenant ref", err)
			}
			if err := execInsertSLO(c, tx, slo); err != nil {
				return mapPGError("insert slo definition", err)
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", slo.TenantID), attribute.String("slo.id", slo.ID))
}

func execInsertSLO(ctx context.Context, tx *sql.Tx, slo contracts.SLODefinition) error {
	_, err := tx.ExecContext(
		ctx, queries.FlowInsertSLODefinition,
		slo.TenantID, slo.ID, slo.PublicID, slo.ServiceName, slo.Namespace, slo.OwnerGroup, slo.Name,
		string(slo.SLIKind), slo.TargetPpm, slo.WindowDays, slo.GoodEventsQuery, slo.TotalEventsQuery,
		slo.LatencyThresholdMs, slo.MinTrafficFloor, slo.MinAbsoluteErrorCount,
		string(slo.FreezeMode), string(slo.CRDFamily), string(slo.Status), "{}", slo.Version, slo.CreatedAt, slo.UpdatedAt,
	)
	return err
}

func (a *PostgresSLORepositoryAdapter) GetSLODefinitionByID(ctx context.Context, tenantID string, id string) (*contracts.SLODefinition, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_slo", func(c context.Context) (*contracts.SLODefinition, error) {
		var out *contracts.SLODefinition
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanSLODefinition(tx.QueryRowContext(c, queries.FlowSelectSLODefinitionByID, tenantID, id))
			if sErr != nil {
				return mapPGError("select slo definition", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("slo.id", id))
}

func (a *PostgresSLORepositoryAdapter) GetSLODefinitionByService(ctx context.Context, tenantID string, serviceName string) (*contracts.SLODefinition, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_slo_by_service", func(c context.Context) (*contracts.SLODefinition, error) {
		var out *contracts.SLODefinition
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanSLODefinition(tx.QueryRowContext(c, queries.FlowSelectSLODefinitionByService, tenantID, serviceName))
			if sErr != nil {
				return mapPGError("select slo by service", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("service.name", serviceName))
}

func (a *PostgresSLORepositoryAdapter) ListSLODefinitions(ctx context.Context, filter contracts.SLOFilter) ([]contracts.SLODefinition, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.list_slos", func(c context.Context) ([]contracts.SLODefinition, error) {
		out := make([]contracts.SLODefinition, 0)
		limit := normalizeLimit(filter.Limit)
		err := a.withTenantTx(c, filter.TenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(c, queries.FlowListSLODefinitions, filter.TenantID, filter.ServiceName, string(filter.Status), filter.Cursor, limit)
			if qErr != nil {
				return mapPGError("list slo definitions", qErr)
			}
			defer rows.Close()
			return collectSLORows(rows, &out)
		})
		return out, err
	}, attribute.String("tenant.id", filter.TenantID))
}

func collectSLORows(rows *sql.Rows, out *[]contracts.SLODefinition) error {
	for rows.Next() {
		rec, err := scanSLODefinition(rows)
		if err != nil {
			return mapPGError("scan slo definition", err)
		}
		*out = append(*out, rec)
	}
	return mapPGError("iterate slo definitions", rows.Err())
}

func (a *PostgresSLORepositoryAdapter) UpdateSLOLifecycleWithOutbox(
	ctx context.Context,
	slo contracts.SLODefinition,
	expectedVer int64,
	evt contracts.OutboxEvent,
) error {
	return instrument.ClientSpan(ctx, "db.slo_management.update_slo_lifecycle", func(c context.Context) error {
		return a.withTenantTx(c, slo.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateSLOStatus, string(slo.Status), slo.UpdatedAt, slo.TenantID, slo.ID, expectedVer)
			if err != nil {
				return mapPGError("update slo lifecycle", err)
			}
			if rErr := requireOneRowAffected(res, "slo definition optimistic version conflict"); rErr != nil {
				return rErr
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", slo.TenantID), attribute.String("slo.id", slo.ID))
}

func (a *PostgresSLORepositoryAdapter) UpdateSLOSpecWithOutbox(ctx context.Context, slo contracts.SLODefinition, expectedVer int64, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.slo_management.update_slo_spec", func(c context.Context) error {
		return a.withTenantTx(c, slo.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateSLOSpec, slo.TargetPpm, slo.WindowDays, slo.Description, slo.UpdatedAt, slo.TenantID, slo.ID, expectedVer)
			if err != nil {
				return mapPGError("update slo spec", err)
			}
			if rErr := requireOneRowAffected(res, "slo definition optimistic version conflict"); rErr != nil {
				return rErr
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", slo.TenantID), attribute.String("slo.id", slo.ID))
}

func (a *PostgresSLORepositoryAdapter) PersistEvaluationWithFreezeAndOutbox(ctx context.Context, in ports.PersistEvaluationInput) error {
	return instrument.ClientSpan(ctx, "db.slo_management.persist_evaluation", func(c context.Context) error {
		return a.withTenantTx(c, in.Evaluation.TenantID, func(tx *sql.Tx) error {
			if err := execInsertEvaluation(c, tx, in.Evaluation); err != nil {
				return mapPGError("insert slo evaluation", err)
			}
			if err := applyTxFreezeAndSLOUpdates(c, tx, in); err != nil {
				return err
			}
			return execInsertOutboxBatch(c, tx, in.OutboxEvents)
		})
	}, attribute.String("tenant.id", in.Evaluation.TenantID), attribute.String("slo.id", in.Evaluation.SLOID))
}

func applyTxFreezeAndSLOUpdates(ctx context.Context, tx *sql.Tx, in ports.PersistEvaluationInput) error {
	if in.SLOChanged {
		res, err := tx.ExecContext(ctx, queries.FlowUpdateSLOStatus, string(in.SLO.Status), in.SLO.UpdatedAt, in.SLO.TenantID, in.SLO.ID, in.ExpectedSLOVer)
		if err != nil {
			return mapPGError("update slo status on evaluation", err)
		}
		if rErr := requireOneRowAffected(res, "slo status optimistic version conflict"); rErr != nil {
			return rErr
		}
	}
	if in.Freeze != nil {
		if err := execInsertFreeze(ctx, tx, *in.Freeze); err != nil {
			return mapPGError("insert error budget freeze", err)
		}
	}
	if in.RecoverFreezeID != "" {
		res, err := tx.ExecContext(ctx, queries.FlowRecoverFreeze, in.Evaluation.EvaluatedAt, in.Evaluation.TenantID, in.RecoverFreezeID, in.RecoverFreezeVer)
		if err != nil {
			return mapPGError("recover error budget freeze", err)
		}
		return requireOneRowAffected(res, "freeze recovery optimistic version conflict")
	}
	return nil
}

func execInsertEvaluation(ctx context.Context, tx *sql.Tx, e contracts.SLOEvaluation) error {
	_, err := tx.ExecContext(
		ctx, queries.FlowInsertEvaluation,
		e.TenantID, e.ID, e.PublicID, e.SLOID, e.ServiceName, e.TotalRequests, e.ConsumedErrors,
		e.AllowableErrors, e.SLIPpm, e.RemainingBudgetPpm, e.Long1hBurnMilli, e.Short5mBurnMilli,
		e.Long6hBurnMilli, e.Short30mBurnMilli, e.SlowLongBurnMilli, e.SlowShortBurnMilli,
		e.LowVolumeDeferred, string(e.BudgetState), string(e.BurnClassification), e.EvaluatedAt, e.CreatedAt,
	)
	return err
}

func execInsertFreeze(ctx context.Context, tx *sql.Tx, f contracts.ErrorBudgetFreeze) error {
	_, err := tx.ExecContext(
		ctx, queries.FlowInsertFreeze,
		f.TenantID, f.ID, f.PublicID, f.SLOID, f.ServiceName, string(f.FreezeMode),
		f.RemainingBudgetPpm, string(f.Status), f.Reason, f.ActivatedAt, f.RecoveredAt,
		f.Version, f.CreatedAt, f.UpdatedAt,
	)
	return err
}

func (a *PostgresSLORepositoryAdapter) GetLatestEvaluationBySLO(ctx context.Context, tenantID string, sloID string) (*contracts.SLOEvaluation, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_latest_eval", func(c context.Context) (*contracts.SLOEvaluation, error) {
		var out *contracts.SLOEvaluation
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanEvaluation(tx.QueryRowContext(c, queries.FlowSelectLatestEvaluationBySLO, tenantID, sloID))
			if sErr != nil {
				return mapPGError("select latest evaluation", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("slo.id", sloID))
}

func (a *PostgresSLORepositoryAdapter) CreateAlertDispatchIntent(ctx context.Context, d contracts.AlertDispatch) (*contracts.AlertDispatch, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.create_dispatch_intent", func(c context.Context) (*contracts.AlertDispatch, error) {
		var out *contracts.AlertDispatch
		err := a.withTenantTx(c, d.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(
				c, queries.FlowInsertAlertDispatch,
				d.TenantID, d.ID, d.PublicID, d.SLOID, d.EvaluationID, d.IdempotencyKey,
				string(d.Channel), string(d.Severity), d.BurnRateMilli, d.SLAMinutes, string(d.Status),
				d.ExternalRef, d.LastError, d.Version, d.CreatedAt, d.UpdatedAt,
			); err != nil {
				return mapPGError("insert alert dispatch intent", err)
			}
			rec, sErr := scanAlertDispatch(tx.QueryRowContext(c, queries.FlowSelectAlertDispatchByIdemp, d.TenantID, d.IdempotencyKey))
			if sErr != nil {
				return mapPGError("select alert dispatch intent", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", d.TenantID), attribute.String("slo.id", d.SLOID))
}

func (a *PostgresSLORepositoryAdapter) UpdateAlertDispatchWithOutbox(
	ctx context.Context,
	d contracts.AlertDispatch,
	expectedVer int64,
	evt *contracts.OutboxEvent,
) error {
	return instrument.ClientSpan(ctx, "db.slo_management.update_dispatch", func(c context.Context) error {
		return a.withTenantTx(c, d.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateAlertDispatch, string(d.Status), d.ExternalRef, d.LastError, d.UpdatedAt, d.TenantID, d.ID, expectedVer)
			if err != nil {
				return mapPGError("update alert dispatch", err)
			}
			if rErr := requireOneRowAffected(res, "alert dispatch optimistic version conflict"); rErr != nil {
				return rErr
			}
			if evt != nil {
				return execInsertOutbox(c, tx, *evt)
			}
			return nil
		})
	}, attribute.String("tenant.id", d.TenantID), attribute.String("dispatch.id", d.ID))
}

func (a *PostgresSLORepositoryAdapter) GetActiveFreezeBySLO(ctx context.Context, tenantID string, sloID string) (*contracts.ErrorBudgetFreeze, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_active_freeze", func(c context.Context) (*contracts.ErrorBudgetFreeze, error) {
		var out *contracts.ErrorBudgetFreeze
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanFreeze(tx.QueryRowContext(c, queries.FlowSelectActiveFreezeBySLO, tenantID, sloID))
			if stderrors.Is(sErr, sql.ErrNoRows) {
				return nil
			}
			if sErr != nil {
				return mapPGError("select active freeze", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("slo.id", sloID))
}

func (a *PostgresSLORepositoryAdapter) CreateOverrideWithOutbox(ctx context.Context, ov contracts.BudgetOverride, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.slo_management.create_override", func(c context.Context) error {
		return a.withTenantTx(c, ov.TenantID, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(
				c, queries.FlowInsertOverride,
				ov.TenantID, ov.ID, ov.PublicID, ov.SLOID, ov.ServiceName, ov.OverrideTokenHash,
				ov.ApprovedBy, ov.ApproverRole, ov.Justification, ov.DeploymentID, ov.ExpiresAt,
				ov.ConsumedAt, string(ov.Status), ov.Version, ov.CreatedAt, ov.UpdatedAt,
			)
			if err != nil {
				return mapPGError("insert budget override", err)
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", ov.TenantID), attribute.String("slo.id", ov.SLOID))
}

func (a *PostgresSLORepositoryAdapter) GetOverrideByID(ctx context.Context, tenantID string, id string) (*contracts.BudgetOverride, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_override", func(c context.Context) (*contracts.BudgetOverride, error) {
		var out *contracts.BudgetOverride
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanOverride(tx.QueryRowContext(c, queries.FlowSelectOverrideByID, tenantID, id))
			if sErr != nil {
				return mapPGError("select override by id", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("override.id", id))
}

func (a *PostgresSLORepositoryAdapter) GetOverrideByTokenHash(ctx context.Context, tenantID string, tokenHash string) (*contracts.BudgetOverride, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_override_by_hash", func(c context.Context) (*contracts.BudgetOverride, error) {
		var out *contracts.BudgetOverride
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanOverride(tx.QueryRowContext(c, queries.FlowSelectOverrideByHash, tenantID, tokenHash))
			if stderrors.Is(sErr, sql.ErrNoRows) {
				return nil
			}
			if sErr != nil {
				return mapPGError("select override by hash", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID))
}

func (a *PostgresSLORepositoryAdapter) ConsumeOverrideWithOutbox(
	ctx context.Context,
	ov contracts.BudgetOverride,
	expectedVer int64,
	now time.Time,
	evt contracts.OutboxEvent,
) error {
	return instrument.ClientSpan(ctx, "db.slo_management.consume_override", func(c context.Context) error {
		return a.withTenantTx(c, ov.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowConsumeOverride, ov.TenantID, ov.ID, ov.DeploymentID, now, expectedVer)
			if err != nil {
				return mapPGError("consume override", err)
			}
			if rErr := requireOneRowAffected(res, "override already consumed, expired, or version mismatch"); rErr != nil {
				return rErr
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", ov.TenantID), attribute.String("override.id", ov.ID))
}

func (a *PostgresSLORepositoryAdapter) UpdateOverrideStatusWithOutbox(
	ctx context.Context,
	ov contracts.BudgetOverride,
	expectedVer int64,
	evt contracts.OutboxEvent,
) error {
	return instrument.ClientSpan(ctx, "db.slo_management.update_override_status", func(c context.Context) error {
		return a.withTenantTx(c, ov.TenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(c, queries.FlowUpdateOverrideStatus, string(ov.Status), ov.UpdatedAt, ov.TenantID, ov.ID, expectedVer)
			if err != nil {
				return mapPGError("update override status", err)
			}
			if rErr := requireOneRowAffected(res, "override optimistic version conflict"); rErr != nil {
				return rErr
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", ov.TenantID), attribute.String("override.id", ov.ID))
}

func (a *PostgresSLORepositoryAdapter) SaveMonthlyScorecardWithOutbox(ctx context.Context, sc contracts.MonthlyScorecard, evt contracts.OutboxEvent) error {
	return instrument.ClientSpan(ctx, "db.slo_management.save_scorecard", func(c context.Context) error {
		entriesRaw, mErr := json.Marshal(sc.Entries)
		if mErr != nil {
			return instrument.NewError("PortErrorInternal", "marshal scorecard entries failed", mErr)
		}
		return a.withTenantTx(c, sc.TenantID, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(
				c, queries.FlowInsertMonthlyScorecard,
				sc.TenantID, sc.ID, sc.PublicID, sc.PeriodMonth, sc.ServiceCount,
				sc.MetCount, sc.BreachedCount, string(entriesRaw), sc.GeneratedAt, sc.CreatedAt,
			); err != nil {
				return mapPGError("insert monthly scorecard", err)
			}
			return execInsertOutbox(c, tx, evt)
		})
	}, attribute.String("tenant.id", sc.TenantID), attribute.String("period.month", sc.PeriodMonth))
}

func (a *PostgresSLORepositoryAdapter) ListMonthlyScorecards(ctx context.Context, filter contracts.ScorecardFilter) ([]contracts.MonthlyScorecard, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.list_scorecards", func(c context.Context) ([]contracts.MonthlyScorecard, error) {
		out := make([]contracts.MonthlyScorecard, 0)
		limit := normalizeLimit(filter.Limit)
		err := a.withTenantTx(c, filter.TenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(c, queries.FlowListMonthlyScorecards, filter.TenantID, filter.Cursor, limit)
			if qErr != nil {
				return mapPGError("list monthly scorecards", qErr)
			}
			defer rows.Close()
			return collectScorecardRows(rows, &out)
		})
		return out, err
	}, attribute.String("tenant.id", filter.TenantID))
}

func (a *PostgresSLORepositoryAdapter) GetEvaluationBefore(ctx context.Context, tenantID, sloID string, before time.Time) (*contracts.SLOEvaluation, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_eval_before", func(c context.Context) (*contracts.SLOEvaluation, error) {
		var out *contracts.SLOEvaluation
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanEvaluation(tx.QueryRowContext(c, queries.FlowSelectEvaluationBefore, tenantID, sloID, before))
			if stderrors.Is(sErr, sql.ErrNoRows) {
				return nil
			}
			if sErr != nil {
				return mapPGError("select evaluation before", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID), attribute.String("slo.id", sloID))
}

func (a *PostgresSLORepositoryAdapter) GetScorecardByMonth(ctx context.Context, tenantID, month string) (*contracts.MonthlyScorecard, error) {
	return instrument.ClientSpanResult(ctx, "db.slo_management.get_scorecard_month", func(c context.Context) (*contracts.MonthlyScorecard, error) {
		var out *contracts.MonthlyScorecard
		err := a.withTenantTx(c, tenantID, func(tx *sql.Tx) error {
			rec, sErr := scanScorecard(tx.QueryRowContext(c, queries.FlowSelectScorecardByMonth, tenantID, month))
			if stderrors.Is(sErr, sql.ErrNoRows) {
				return nil
			}
			if sErr != nil {
				return mapPGError("select scorecard by month", sErr)
			}
			out = &rec
			return nil
		})
		return out, err
	}, attribute.String("tenant.id", tenantID))
}

func collectScorecardRows(rows *sql.Rows, out *[]contracts.MonthlyScorecard) error {
	for rows.Next() {
		rec, err := scanScorecard(rows)
		if err != nil {
			return mapPGError("scan monthly scorecard", err)
		}
		*out = append(*out, rec)
	}
	return mapPGError("iterate monthly scorecards", rows.Err())
}

func execInsertOutboxBatch(ctx context.Context, tx *sql.Tx, evts []contracts.OutboxEvent) error {
	for _, evt := range evts {
		if err := execInsertOutbox(ctx, tx, evt); err != nil {
			return err
		}
	}
	return nil
}

func execInsertOutbox(ctx context.Context, tx *sql.Tx, evt contracts.OutboxEvent) error {
	_, err := tx.ExecContext(
		ctx, queries.FlowInsertOutboxEvent,
		evt.TenantID, evt.ID, evt.AggregateType, evt.AggregateID, evt.AggregateVersion,
		evt.EventType, evt.SchemaVersion, evt.PayloadJSON, evt.OccurredAt,
	)
	if err == nil {
		instrument.AddEvent(ctx, "outbox.appended", attribute.String("event.type", evt.EventType), attribute.String("event.id", evt.ID))
	}
	return mapPGError("insert outbox event", err)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSLODefinition(s rowScanner) (contracts.SLODefinition, error) {
	var rec contracts.SLODefinition
	var kindStr, freezeStr, crdStr, statusStr string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.ServiceName, &rec.Namespace, &rec.OwnerGroup,
		&rec.Name, &kindStr, &rec.TargetPpm, &rec.WindowDays, &rec.GoodEventsQuery, &rec.TotalEventsQuery,
		&rec.LatencyThresholdMs, &rec.MinTrafficFloor, &rec.MinAbsoluteErrorCount,
		&freezeStr, &crdStr, &statusStr, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt, &rec.Description,
	)
	if err != nil {
		return rec, err
	}
	rec.SLIKind = contracts.SLIKind(kindStr)
	rec.FreezeMode = contracts.FreezeMode(freezeStr)
	rec.CRDFamily = contracts.CRDFamily(crdStr)
	rec.Status = contracts.SLOStatus(statusStr)
	return rec, nil
}

func scanEvaluation(s rowScanner) (contracts.SLOEvaluation, error) {
	var rec contracts.SLOEvaluation
	var stateStr, burnStr string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.SLOID, &rec.ServiceName, &rec.TotalRequests,
		&rec.ConsumedErrors, &rec.AllowableErrors, &rec.SLIPpm, &rec.RemainingBudgetPpm,
		&rec.Long1hBurnMilli, &rec.Short5mBurnMilli, &rec.Long6hBurnMilli, &rec.Short30mBurnMilli,
		&rec.SlowLongBurnMilli, &rec.SlowShortBurnMilli, &rec.LowVolumeDeferred,
		&stateStr, &burnStr, &rec.EvaluatedAt, &rec.CreatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.BudgetState = contracts.BudgetState(stateStr)
	rec.BurnClassification = contracts.BurnClassification(burnStr)
	return rec, nil
}

func scanAlertDispatch(s rowScanner) (contracts.AlertDispatch, error) {
	var rec contracts.AlertDispatch
	var chStr, sevStr, statusStr string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.SLOID, &rec.EvaluationID, &rec.IdempotencyKey,
		&chStr, &sevStr, &rec.BurnRateMilli, &rec.SLAMinutes, &statusStr,
		&rec.ExternalRef, &rec.LastError, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.Channel = contracts.AlertChannel(chStr)
	rec.Severity = contracts.BurnClassification(sevStr)
	rec.Status = contracts.DispatchStatus(statusStr)
	return rec, nil
}

func scanFreeze(s rowScanner) (contracts.ErrorBudgetFreeze, error) {
	var rec contracts.ErrorBudgetFreeze
	var modeStr, statusStr string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.SLOID, &rec.ServiceName, &modeStr,
		&rec.RemainingBudgetPpm, &statusStr, &rec.Reason, &rec.ActivatedAt, &rec.RecoveredAt,
		&rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.FreezeMode = contracts.FreezeMode(modeStr)
	rec.Status = contracts.FreezeStatus(statusStr)
	return rec, nil
}

func scanOverride(s rowScanner) (contracts.BudgetOverride, error) {
	var rec contracts.BudgetOverride
	var statusStr string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.SLOID, &rec.ServiceName, &rec.OverrideTokenHash,
		&rec.ApprovedBy, &rec.ApproverRole, &rec.Justification, &rec.DeploymentID, &rec.ExpiresAt,
		&rec.ConsumedAt, &statusStr, &rec.Version, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.Status = contracts.OverrideStatus(statusStr)
	return rec, nil
}

func scanScorecard(s rowScanner) (contracts.MonthlyScorecard, error) {
	var rec contracts.MonthlyScorecard
	var entriesRaw string
	err := s.Scan(
		&rec.TenantID, &rec.ID, &rec.PublicID, &rec.PeriodMonth, &rec.ServiceCount,
		&rec.MetCount, &rec.BreachedCount, &entriesRaw, &rec.GeneratedAt, &rec.CreatedAt,
	)
	if err != nil {
		return rec, err
	}
	if uErr := json.Unmarshal([]byte(entriesRaw), &rec.Entries); uErr != nil {
		return rec, instrument.NewError("PortErrorInternal", "unmarshal scorecard entries_json failed", uErr)
	}
	return rec, nil
}

func normalizeLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 200
	}
	return limit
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
	if stderrors.As(err, &pqErr) {
		switch pqErr.Code {
		case "23505":
			return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorConflict, Message: op + ": duplicate conflict", Cause: err})
		case "23503":
			return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: op + ": foreign key rejected", Cause: err})
		case "P0001":
			if strings.Contains(pqErr.Message, "optimistic version conflict") {
				return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorConflict, Message: op + ": optimistic version conflict", Cause: err})
			}
			return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: op + ": database policy rejected", Cause: err})
		}
	}
	var portErr *kernel.PortError
	if stderrors.As(err, &portErr) {
		return instrument.FromExternal(portErr)
	}
	return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorInternal, Message: op, Cause: err})
}
