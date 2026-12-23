/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES REPOSITORY ADAPTER (V.3 role 11, DC-72, G-09, OB v4.0)

1. Purpose:
   - Persists RollbackEvent, ServiceFreeze, and Outbox records in PostgreSQL under schema automated_rollback.
   - Wraps transactions with OB v4.0 uow/repository/db/outbox spans, single-origin external error capture,
     and traceparent propagation in outbox payloads (OB-51).
2. Invariants:
   - Enforces tenant_id session context (db.BeginFeatureTx) and version CAS on updates.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

var (
	naturalConstraints = map[string]string{
		"rb_freezes_tenant_service_uq": "service freeze already exists for tenant",
		"rb_events_public_id_uq":       "rollback event publicId already exists",
	}
	ruleByConstraint = map[string]string{
		"rb_events_public_id_fmt_ck": "DC-20",
		"rb_events_mode_ck":          "RB-02",
		"rb_events_status_ck":        "RB-04",
		"rb_freezes_breaker_ck":      "RB-06",
		"rb_events_tenant_fk":        "DC-71",
		"rb_freezes_tenant_fk":       "DC-71",
	}
)

func mapPGError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == contracts.ActiveRolloutConstraint {
		return contracts.ErrRolloutAlreadyRollingBack
	}
	mapped := db.MapPostgresError(err, naturalConstraints, ruleByConstraint)
	if mapped != nil {
		return instrument.FromExternal(mapped)
	}
	return nil
}

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(pool *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: pool}
}

func sanitizeUUID(val string) string {
	if _, err := uuid.Parse(val); err != nil {
		return uuid.New().String()
	}
	return val
}

func (a *PostgresRepositoryAdapter) beginTx(ctx context.Context, tenantID string) (*sql.Tx, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, sharederrors.NewForbiddenError("tenant context is required for repository transaction")
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{
		Schema:   "automated_rollback",
		Role:     "svc_automated_rollback",
		TenantID: tenantID,
	})
	if err != nil {
		return nil, instrument.FromExternal(err)
	}
	return tx, nil
}

func wrapRepoOp(ctx context.Context, op, table, tenantID string, fn func(context.Context) error) error {
	start := time.Now()
	err := instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "repository", Op: op, MinDepth: instrument.D2,
	}, fn, attribute.String("db.system", "postgresql"), attribute.String("db.sql.table", table), attribute.String("tenant.id", tenantID))
	outcome, errKind := "success", ""
	if err != nil {
		outcome, errKind = "error", "storage"
	}
	observability.RecordIntegrationCall("automated-rollback-postgres-ledger", op, outcome, errKind, time.Since(start))
	return err
}

func (a *PostgresRepositoryAdapter) GetServiceFreeze(ctx context.Context, tenantID, serviceName string) (*contracts.ServiceFreeze, error) {
	var out *contracts.ServiceFreeze
	err := wrapRepoOp(ctx, "get_freeze", "automated_rollback.service_freezes", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.select automated_rollback.service_freezes", func(dctx context.Context) error {
			rec, scanErr := scanFreezeRow(tx.QueryRowContext(dctx, queries.QueryGetServiceFreeze, tenantID, serviceName))
			if scanErr != nil {
				return scanErr
			}
			out = rec
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
	})
	return out, err
}

func scanFreezeRow(row *sql.Row) (*contracts.ServiceFreeze, error) {
	var f contracts.ServiceFreeze
	var shasJSON []byte
	var breaker string
	err := row.Scan(
		&f.ID, &f.TenantID, &f.ServiceName, &f.FrozenUntilNewSHA, &f.LastRolledBackSHA, &shasJSON,
		&f.RollbackCountInWindow, &f.WindowStartedAt, &breaker, &f.LastResetBy, &f.LastResetReason,
		&f.CorrelationID, &f.Version, &f.CreatedAt, &f.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapPGError(err)
	}
	f.BreakerState = contracts.BreakerState(breaker)
	if unmarshalErr := json.Unmarshal(shasJSON, &f.RolledBackSHAs); unmarshalErr != nil {
		return nil, sharederrors.NewInternalError("corrupt rolled_back_shas payload", unmarshalErr)
	}
	return &f, nil
}

func (a *PostgresRepositoryAdapter) SaveRollbackAndFreeze(ctx context.Context, event contracts.RollbackEvent, freeze contracts.ServiceFreeze, eventType string) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "uow", Op: "save_rollback_and_freeze", MinDepth: instrument.D2,
	}, func(ctx context.Context) error {
		tx, err := a.beginTx(ctx, event.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := a.execSaveTx(ctx, tx, event, freeze, eventType); err != nil {
			return err
		}
		return tx.Commit()
	}, attribute.String("tenant.id", event.TenantID))
}

func (a *PostgresRepositoryAdapter) execSaveTx(ctx context.Context, tx *sql.Tx, event contracts.RollbackEvent, freeze contracts.ServiceFreeze, eventType string) error {
	if err := wrapRepoOp(ctx, "save", "automated_rollback.rollback_events", event.TenantID, func(rctx context.Context) error {
		return instrument.ClientSpan(rctx, "db.insert automated_rollback.rollback_events", func(dctx context.Context) error {
			if _, err := tx.ExecContext(dctx, queries.QueryUpsertTenantRef, event.TenantID); err != nil {
				return mapPGError(err)
			}
			_, err := tx.ExecContext(dctx, queries.QueryInsertRollbackEvent,
				event.TenantID, event.ID, event.PublicID, event.ServiceName, event.RolloutID,
				event.AbortedSHA, event.TargetSHA, string(event.Mode), string(event.Status),
				event.Reason, event.RevertPRURL, event.ArgoCDSyncedSHA, event.QuarantinedPod,
				event.ForensicBundleRef, sanitizeUUID(event.CorrelationID), event.Version, event.CreatedAt, event.UpdatedAt,
				string(event.PageOutcome), string(event.Outcome), event.StableAt, event.GitSyncedAt, event.OutcomeAt,
				nullableText(event.DeployRunID), event.ImageDigest,
			)
			return mapPGError(err)
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "INSERT"))
	}); err != nil {
		return err
	}
	if err := upsertFreezeTx(ctx, tx, freeze); err != nil {
		return err
	}
	return appendOutboxTx(ctx, tx, outboxEntry{
		tenantID: event.TenantID, aggregateID: event.PublicID, eventType: eventType, payload: event,
	})
}

func upsertFreezeTx(ctx context.Context, tx *sql.Tx, freeze contracts.ServiceFreeze) error {
	return instrument.ClientSpan(ctx, "db.upsert automated_rollback.service_freezes", func(dctx context.Context) error {
		shasJSON, err := json.Marshal(freeze.RolledBackSHAs)
		if err != nil {
			return sharederrors.NewInternalError("marshal rolled_back_shas failed", err)
		}
		existing, err := scanFreezeRow(tx.QueryRowContext(dctx, queries.QueryGetServiceFreeze, freeze.TenantID, freeze.ServiceName))
		if err != nil {
			return err
		}
		instrument.Snapshot(dctx, "repository", instrument.SnapshotField{Key: "table", Value: "automated_rollback.service_freezes", Class: instrument.DataClassInternal})
		if existing == nil {
			_, err = tx.ExecContext(dctx, queries.QueryInsertServiceFreeze,
				freeze.TenantID, freeze.ID, freeze.ServiceName, freeze.FrozenUntilNewSHA, freeze.LastRolledBackSHA,
				shasJSON, freeze.RollbackCountInWindow, freeze.WindowStartedAt, string(freeze.BreakerState),
				freeze.LastResetBy, freeze.LastResetReason, sanitizeUUID(freeze.CorrelationID),
				freeze.Version, freeze.CreatedAt, freeze.UpdatedAt,
			)
			return mapPGError(err)
		}
		return updateFreezeCASTx(dctx, tx, freeze, shasJSON)
	}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "UPSERT"))
}

func updateFreezeCASTx(ctx context.Context, tx *sql.Tx, freeze contracts.ServiceFreeze, shasJSON []byte) error {
	res, err := tx.ExecContext(ctx, queries.QueryUpdateServiceFreezeCAS,
		freeze.FrozenUntilNewSHA, freeze.LastRolledBackSHA, shasJSON, freeze.RollbackCountInWindow,
		freeze.WindowStartedAt, string(freeze.BreakerState), freeze.LastResetBy, freeze.LastResetReason,
		freeze.UpdatedAt, freeze.TenantID, freeze.ID, freeze.Version,
	)
	if err != nil {
		return mapPGError(err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return sharederrors.NewConflictError("concurrent service freeze modification detected")
	}
	return nil
}

func (a *PostgresRepositoryAdapter) GetRollbackByPublicID(ctx context.Context, tenantID, publicID string) (*contracts.RollbackEvent, error) {
	var out *contracts.RollbackEvent
	err := wrapRepoOp(ctx, "get_rollback", "automated_rollback.rollback_events", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.select automated_rollback.rollback_events", func(dctx context.Context) error {
			ev, scanErr := scanRollbackRow(tx.QueryRowContext(dctx, queries.QueryGetRollbackByPublicID, tenantID, publicID))
			if scanErr != nil {
				return scanErr
			}
			out = ev
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
	})
	return out, err
}

func scanRollbackRow(scanner interface{ Scan(...any) error }) (*contracts.RollbackEvent, error) {
	var ev contracts.RollbackEvent
	var modeStr, statusStr, pageStr, outcomeStr string
	var stableAt, syncedAt, outcomeAt sql.NullTime
	var runID sql.NullString
	err := scanner.Scan(
		&ev.ID, &ev.PublicID, &ev.TenantID, &ev.ServiceName, &ev.RolloutID, &ev.AbortedSHA,
		&ev.TargetSHA, &modeStr, &statusStr, &ev.Reason, &ev.RevertPRURL, &ev.ArgoCDSyncedSHA,
		&ev.QuarantinedPod, &ev.ForensicBundleRef, &ev.CorrelationID, &ev.Version, &ev.CreatedAt, &ev.UpdatedAt,
		&pageStr, &outcomeStr, &stableAt, &syncedAt, &outcomeAt, &runID, &ev.ImageDigest,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sharederrors.NewNotFoundError("rollback event not found")
	}
	if err != nil {
		return nil, mapPGError(err)
	}
	ev.Mode = contracts.RollbackMode(modeStr)
	ev.Status = contracts.RollbackStatus(statusStr)
	ev.PageOutcome, ev.Outcome = contracts.PageOutcome(pageStr), contracts.RollbackOutcome(outcomeStr)
	ev.StableAt, ev.GitSyncedAt, ev.OutcomeAt = nullTimePtr(stableAt), nullTimePtr(syncedAt), nullTimePtr(outcomeAt)
	ev.DeployRunID = runID.String
	return &ev, nil
}

func nullableText(v string) sql.NullString {
	return sql.NullString{String: v, Valid: v != ""}
}

func nullTimePtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func (a *PostgresRepositoryAdapter) ListRollbacks(ctx context.Context, tenantID string) ([]contracts.RollbackEvent, error) {
	var out []contracts.RollbackEvent
	err := wrapRepoOp(ctx, "list_rollbacks", "automated_rollback.rollback_events", tenantID, func(ctx context.Context) error {
		tx, txErr := a.beginTx(ctx, tenantID)
		if txErr != nil {
			return txErr
		}
		defer func() { _ = tx.Rollback() }()
		return instrument.ClientSpan(ctx, "db.select automated_rollback.rollback_events", func(dctx context.Context) error {
			rows, qErr := tx.QueryContext(dctx, queries.QueryListRollbacksByTenant, tenantID)
			if qErr != nil {
				return mapPGError(qErr)
			}
			defer func() { _ = rows.Close() }()
			out, qErr = collectRollbackRows(rows)
			if qErr != nil {
				return qErr
			}
			instrument.Snapshot(dctx, "repository", instrument.SnapshotField{Key: "rows", Value: len(out), Class: instrument.DataClassInternal})
			return tx.Commit()
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "SELECT"))
	})
	return out, err
}

func collectRollbackRows(rows *sql.Rows) ([]contracts.RollbackEvent, error) {
	list := make([]contracts.RollbackEvent, 0)
	for rows.Next() {
		ev, err := scanRollbackRow(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *ev)
	}
	if err := rows.Err(); err != nil {
		return nil, mapPGError(err)
	}
	return list, nil
}

func (a *PostgresRepositoryAdapter) UpdateRollbackStatus(ctx context.Context, event contracts.RollbackEvent, eventType string) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "uow", Op: "update_rollback", MinDepth: instrument.D2,
	}, func(ctx context.Context) error {
		tx, err := a.beginTx(ctx, event.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := a.execUpdateRollbackTx(ctx, tx, event); err != nil {
			return err
		}
		if err := appendOutboxTx(ctx, tx, outboxEntry{
			tenantID: event.TenantID, aggregateID: event.PublicID, eventType: eventType, payload: event,
		}); err != nil {
			return err
		}
		return tx.Commit()
	}, attribute.String("tenant.id", event.TenantID))
}

func (a *PostgresRepositoryAdapter) execUpdateRollbackTx(ctx context.Context, tx *sql.Tx, event contracts.RollbackEvent) error {
	return wrapRepoOp(ctx, "update_rollback", "automated_rollback.rollback_events", event.TenantID, func(rctx context.Context) error {
		return instrument.ClientSpan(rctx, "db.update automated_rollback.rollback_events", func(dctx context.Context) error {
			res, execErr := tx.ExecContext(dctx, queries.QueryUpdateRollbackStatusCAS,
				string(event.Status), event.RevertPRURL, event.ArgoCDSyncedSHA, event.QuarantinedPod,
				event.ForensicBundleRef, event.TenantID, event.ID, event.Version,
				string(event.PageOutcome), string(event.Outcome), event.StableAt, event.GitSyncedAt, event.OutcomeAt,
			)
			if execErr != nil {
				return mapPGError(execErr)
			}
			rows, _ := res.RowsAffected()
			instrument.Snapshot(dctx, "repository", instrument.SnapshotField{Key: "rows_affected", Value: rows, Class: instrument.DataClassInternal})
			if rows == 0 {
				return sharederrors.NewConflictError("concurrent rollback status conflict")
			}
			return nil
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "UPDATE"))
	})
}

func (a *PostgresRepositoryAdapter) ResetServiceBreaker(ctx context.Context, freeze contracts.ServiceFreeze, eventType string) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "uow", Op: "reset_breaker", MinDepth: instrument.D2,
	}, func(ctx context.Context) error {
		tx, err := a.beginTx(ctx, freeze.TenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := a.execResetBreakerTx(ctx, tx, freeze); err != nil {
			return err
		}
		if err := appendOutboxTx(ctx, tx, outboxEntry{
			tenantID: freeze.TenantID, aggregateID: freeze.ServiceName, eventType: eventType, payload: freeze,
		}); err != nil {
			return err
		}
		return tx.Commit()
	}, attribute.String("tenant.id", freeze.TenantID))
}

func (a *PostgresRepositoryAdapter) execResetBreakerTx(ctx context.Context, tx *sql.Tx, freeze contracts.ServiceFreeze) error {
	return wrapRepoOp(ctx, "reset_breaker", "automated_rollback.service_freezes", freeze.TenantID, func(rctx context.Context) error {
		return instrument.ClientSpan(rctx, "db.update automated_rollback.service_freezes", func(dctx context.Context) error {
			shasJSON, mErr := json.Marshal(freeze.RolledBackSHAs)
			if mErr != nil {
				return sharederrors.NewInternalError("marshal rolled_back_shas failed", mErr)
			}
			return updateFreezeCASTx(dctx, tx, freeze, shasJSON)
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "UPDATE"))
	})
}

func (a *PostgresRepositoryAdapter) AppendOutboxEvent(ctx context.Context, tenantID, aggregateID, eventType string, payload any) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "uow", Op: "append_outbox_event", MinDepth: instrument.D2,
	}, func(ctx context.Context) error {
		tx, err := a.beginTx(ctx, tenantID)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := appendOutboxTx(ctx, tx, outboxEntry{tenantID: tenantID, aggregateID: aggregateID, eventType: eventType, payload: payload}); err != nil {
			return err
		}
		return tx.Commit()
	}, attribute.String("tenant.id", tenantID))
}

type outboxEntry struct {
	tenantID    string
	aggregateID string
	eventType   string
	payload     any
}

func appendOutboxTx(ctx context.Context, tx *sql.Tx, entry outboxEntry) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "outbox", Op: "append", MinDepth: instrument.D3,
	}, func(octx context.Context) error {
		envelope := map[string]any{
			"traceparent": fmtTraceparent(octx),
			"eventType":   entry.eventType,
			"payload":     entry.payload,
		}
		body, err := json.Marshal(envelope)
		if err != nil {
			return sharederrors.NewInternalError("marshal outbox payload failed", err)
		}
		eventID := uuid.NewString()
		if err := instrument.ClientSpan(octx, "db.insert automated_rollback.outbox", func(dctx context.Context) error {
			_, xErr := tx.ExecContext(dctx, queries.QueryInsertOutboxEvent, eventID, entry.tenantID, entry.aggregateID, entry.eventType, body)
			return mapPGError(xErr)
		}, attribute.String("db.system", "postgresql"), attribute.String("db.operation", "INSERT")); err != nil {
			return err
		}
		instrument.AddEvent(octx, "outbox.appended", attribute.String("event.type", entry.eventType), attribute.String("event.id", eventID))
		return nil
	})
}

func fmtTraceparent(ctx context.Context) string {
	tid, sid := instrument.TraceID(ctx), instrument.SpanID(ctx)
	if tid == "" || sid == "" {
		return ""
	}
	return "00-" + tid + "-" + sid + "-01"
}
