/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE POSTGRES REPOSITORY ADAPTER (V.3 role 11, Invariant A, G-05, G-09)

1. Purpose:
   - PostgreSQL RepositoryPort on the shared pool. Every tenant operation runs in db.BeginFeatureTx with SET LOCAL ROLE,
     search_path and app.current_tenant_id so FORCE ROW LEVEL SECURITY applies; state changes and their outbox events share one transaction.
2. Invariants:
   - An empty tenant never opens a tenant transaction (refused before BEGIN); platform scope is explicit and read-mostly.
   - By-id reads add tenant_id to the predicate and answer ErrNotFound on mismatch.
   - Optimistic fences: runs, settings, savings and drift answer ErrVersion on a lost race; the stack lock is a conditional upsert.
   - Zero inline SQL; zero inline comments below this header.
*/

package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"internal-developer-platform/src/infra/effect"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	pgSchema       = "infrastructure_as_code"
	pgRole         = "svc_infrastructure_as_code"
	settingsRowID  = "settings"
	pgFetchDefault = 50
)

var resumable = []string{contracts.StatusRequested, contracts.StatusGenerating, contracts.StatusPlanning, contracts.StatusApproved, contracts.StatusApplying, contracts.StatusVerifying}
var lockHolding = []string{contracts.StatusGenerating, contracts.StatusPlanning, contracts.StatusAwaitingApproval, contracts.StatusApproved, contracts.StatusApplying, contracts.StatusVerifying}

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(pool *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: pool}
}

func (a *PostgresRepositoryAdapter) inTx(ctx context.Context, span, tenantID string, fn func(tx *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, span, func(spanCtx context.Context) error {
		return a.inTxScoped(spanCtx, tenantID, fn)
	}, repositoryTxAttrs(span)...)
}

func (a *PostgresRepositoryAdapter) inTxScoped(ctx context.Context, tenantID string, fn func(tx *sql.Tx) error) error {
	if tenantID == "" {
		return contracts.ErrNotFound
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: pgSchema, Role: pgRole, TenantID: tenantID})
	if err != nil {
		return instrument.FromExternal(err)
	}
	return finish(ctx, tx, fn(tx))
}

func (a *PostgresRepositoryAdapter) inPlatformTx(ctx context.Context, span string, fn func(tx *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, span, func(spanCtx context.Context) error {
		return a.inPlatformTxScoped(spanCtx, fn)
	}, repositoryTxAttrs(span)...)
}

func (a *PostgresRepositoryAdapter) inPlatformTxScoped(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: pgSchema, Role: pgRole, Platform: true})
	if err != nil {
		return instrument.FromExternal(err)
	}
	if _, err = tx.ExecContext(ctx, queries.SetPlatformScopeSQL); err != nil {
		_ = tx.Rollback()
		return instrument.FromExternal(err)
	}
	return finish(ctx, tx, fn(tx))
}

func finish(ctx context.Context, tx *sql.Tx, err error) error {
	if err != nil {
		_ = tx.Rollback()
		var pqErr *pq.Error
		if errors.As(err, &pqErr) {
			return instrument.FromExternal(err)
		}
		return err
	}
	return instrument.FromExternal(effect.Commit(ctx, tx))
}

func insertOutbox(ctx context.Context, tx *sql.Tx, ev contracts.OutboxEvent) error {
	return instrument.SpanWithDepth(ctx, contracts.SpanOutboxAppend, instrument.D3, func(ctx context.Context) error {
		trace, err := json.Marshal(stampTrace(ctx, ev.TraceContext))
		if err != nil {
			return instrument.FromExternal(err)
		}
		_, err = tx.ExecContext(ctx, queries.InsertOutboxSQL, ev.TenantID, ev.ID, ev.AggregateID, ev.EventType, string(ev.Payload), ev.OccurredAt, string(trace))
		return instrument.FromExternal(err)
	}, attribute.String(contracts.AttrEventType, ev.EventType), attribute.String(contracts.AttrEventID, ev.ID))
}

func optionalOutbox(ctx context.Context, tx *sql.Tx, ev *contracts.OutboxEvent) error {
	if ev == nil {
		return nil
	}
	return insertOutbox(ctx, tx, *ev)
}

func fenced(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return instrument.FromExternal(err)
	}
	if n == 0 {
		return contracts.ErrVersion
	}
	return nil
}

type runDoc struct {
	contracts.Run
	TraceContext map[string]string `json:"traceContext,omitempty"`
}

func decodeRun(row interface{ Scan(...any) error }) (contracts.Run, error) {
	var run contracts.Run
	var id, requester, idem, hash string
	var doc []byte
	var version int64
	if err := row.Scan(&id, &requester, &idem, &hash, &doc, &version); err != nil {
		return run, err
	}
	var stored runDoc
	if err := json.Unmarshal(doc, &stored); err != nil {
		return run, err
	}
	run = stored.Run
	run.TraceContext = stored.TraceContext
	run.ID, run.PublicID, run.RequesterID, run.IdempotencyKey, run.RequestHash, run.Version = id, id, requester, idem, hash, version
	return run, nil
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresRepositoryAdapter) CreateRun(ctx context.Context, run contracts.Run, ev contracts.OutboxEvent) (contracts.Run, bool, error) {
	created := false
	var out contracts.Run
	err := a.inTx(ctx, contracts.SpanDBInsertRuns, run.TenantID, func(tx *sql.Tx) error {
		run.TraceContext = stampTrace(ctx, run.TraceContext)
		doc, err := json.Marshal(runDoc{Run: run, TraceContext: run.TraceContext})
		if err != nil {
			return instrument.FromExternal(err)
		}
		res, err := tx.ExecContext(ctx, queries.InsertRunSQL, run.TenantID, run.PublicID, run.RequesterID, run.Cloud, run.StackKey, run.Status, run.IdempotencyKey, run.RequestHash, string(doc), run.CreatedAt)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return instrument.FromExternal(err)
		}
		if n == 1 {
			created, run.Version = true, 1
			out = run
			return insertOutbox(ctx, tx, ev)
		}
		out, err = decodeRun(tx.QueryRowContext(ctx, queries.SelectRunByIdemSQL, run.TenantID, run.IdempotencyKey))
		if err == nil && out.RequestHash != run.RequestHash {
			return contracts.ErrConflict
		}
		return notFound(err)
	})
	return out, created, err
}

func (a *PostgresRepositoryAdapter) GetRun(ctx context.Context, tenantID, publicID string) (contracts.Run, error) {
	var run contracts.Run
	err := a.inTx(ctx, contracts.SpanDBSelectRuns, tenantID, func(tx *sql.Tx) error {
		var qErr error
		run, qErr = decodeRun(tx.QueryRowContext(ctx, queries.SelectRunSQL, tenantID, publicID))
		return notFound(qErr)
	})
	return run, err
}

func (a *PostgresRepositoryAdapter) ListRuns(ctx context.Context, tenantID string, f contracts.RunFilter) ([]contracts.Run, error) {
	var out []contracts.Run
	limit := f.Limit
	if limit <= 0 {
		limit = pgFetchDefault
	}
	err := a.inTx(ctx, contracts.SpanDBSelectRuns, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListRunsSQL, tenantID, f.Status, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			run, dErr := decodeRun(rows)
			if dErr != nil {
				return dErr
			}
			out = append(out, run)
		}
		return rows.Err()
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveRun(ctx context.Context, run contracts.Run, ev *contracts.OutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBUpdateRuns, run.TenantID, func(tx *sql.Tx) error {
		doc, err := json.Marshal(runDoc{Run: run, TraceContext: run.TraceContext})
		if err != nil {
			return instrument.FromExternal(err)
		}
		res, err := tx.ExecContext(ctx, queries.UpdateRunSQL, run.TenantID, run.PublicID, run.Status, string(doc), run.UpdatedAt, run.Version)
		if err = fenced(res, err); err != nil {
			return err
		}
		return optionalOutbox(ctx, tx, ev)
	})
}

func (a *PostgresRepositoryAdapter) TenantSpend(ctx context.Context, tenantID string) (float64, error) {
	var total float64
	err := a.inTx(ctx, contracts.SpanDBSelectResources, tenantID, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.TenantSpendSQL, tenantID, contracts.ResourceActive).Scan(&total)
	})
	return total, err
}

func decodeDoc[T any](row interface{ Scan(...any) error }, setVersion func(*T, int64)) (T, error) {
	var out T
	var doc []byte
	var version int64
	if err := row.Scan(&doc, &version); err != nil {
		return out, err
	}
	if err := json.Unmarshal(doc, &out); err != nil {
		return out, err
	}
	setVersion(&out, version)
	return out, nil
}

func queryDocs[T any](ctx context.Context, tx *sql.Tx, setVersion func(*T, int64), query string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		item, dErr := decodeDoc(rows, setVersion)
		if dErr != nil {
			return nil, dErr
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func resourceVersion(r *contracts.Resource, v int64)  { r.Revision = v }
func savingsVersion(s *contracts.Savings, v int64)    { s.Version = v }
func driftVersion(f *contracts.DriftFinding, v int64) { f.Version = v }

func (a *PostgresRepositoryAdapter) GetResource(ctx context.Context, tenantID, publicID string) (contracts.Resource, error) {
	var out contracts.Resource
	err := a.inTx(ctx, contracts.SpanDBSelectResources, tenantID, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = decodeDoc(tx.QueryRowContext(ctx, queries.SelectResourceSQL, tenantID, publicID), resourceVersion)
		return notFound(qErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) ListResources(ctx context.Context, tenantID string, f contracts.ResourceFilter, page contracts.PageAfter) ([]contracts.Resource, error) {
	var out []contracts.Resource
	err := a.inTx(ctx, contracts.SpanDBSelectResources, tenantID, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = queryDocs(ctx, tx, resourceVersion, queries.ListResourcesSQL, tenantID, f.Env, f.Cloud, page.ID, page.Limit)
		return qErr
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) UpsertResource(ctx context.Context, r contracts.Resource) error {
	return a.inTx(ctx, contracts.SpanDBUpsertResources, r.TenantID, func(tx *sql.Tx) error {
		doc, err := json.Marshal(r)
		if err != nil {
			return instrument.FromExternal(err)
		}
		_, err = tx.ExecContext(ctx, queries.UpsertResourceSQL, r.TenantID, r.PublicID, r.StackKey, r.Cloud, r.Env, r.Module, r.DataBearing, r.Monthly, r.Status, r.ExpiresAt, string(doc))
		return err
	})
}

func (a *PostgresRepositoryAdapter) GetSettings(ctx context.Context, tenantID string) (*contracts.Settings, error) {
	var out *contracts.Settings
	err := a.inTx(ctx, contracts.SpanDBSelectTenantSettings, tenantID, func(tx *sql.Tx) error {
		s := contracts.Settings{TenantID: tenantID}
		qErr := tx.QueryRowContext(ctx, queries.SelectSettingsSQL, tenantID, settingsRowID).Scan(&s.BudgetUSD, &s.ChangeThreshold, &s.UpdatedBy, &s.UpdatedAt, &s.Version)
		if errors.Is(qErr, sql.ErrNoRows) {
			return nil
		}
		out = &s
		return qErr
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveSettings(ctx context.Context, s contracts.Settings, ev contracts.OutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBUpsertTenantSettings, s.TenantID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.UpsertSettingsSQL, s.TenantID, settingsRowID, s.BudgetUSD, s.ChangeThreshold, s.UpdatedBy, s.UpdatedAt, s.Version)
		if err = fenced(res, err); err != nil {
			return err
		}
		return insertOutbox(ctx, tx, ev)
	})
}

func (a *PostgresRepositoryAdapter) ListSavings(ctx context.Context, tenantID string, page contracts.PageAfter) ([]contracts.Savings, error) {
	var out []contracts.Savings
	err := a.inTx(ctx, contracts.SpanDBSelectSavings, tenantID, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = queryDocs(ctx, tx, savingsVersion, queries.ListSavingsSQL, tenantID, page.ID, page.Limit)
		return qErr
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) GetSavings(ctx context.Context, tenantID, publicID string) (contracts.Savings, error) {
	var out contracts.Savings
	err := a.inTx(ctx, contracts.SpanDBSelectSavings, tenantID, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = decodeDoc(tx.QueryRowContext(ctx, queries.SelectSavingsSQL, tenantID, publicID), savingsVersion)
		return notFound(qErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveSavings(ctx context.Context, s contracts.Savings, ev *contracts.OutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBUpsertSavings, s.TenantID, func(tx *sql.Tx) error {
		doc, err := json.Marshal(s)
		if err != nil {
			return instrument.FromExternal(err)
		}
		res, err := tx.ExecContext(ctx, queries.UpsertSavingsSQL, s.TenantID, s.PublicID, s.ResourceID, s.Status, string(doc), s.Version, s.CreatedAt)
		if err = fenced(res, err); err != nil {
			return err
		}
		return optionalOutbox(ctx, tx, ev)
	})
}

func (a *PostgresRepositoryAdapter) ListDrift(ctx context.Context, tenantID, stackKey string, page contracts.PageAfter) ([]contracts.DriftFinding, error) {
	var out []contracts.DriftFinding
	err := a.inTx(ctx, contracts.SpanDBSelectDriftFindings, tenantID, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = queryDocs(ctx, tx, driftVersion, queries.ListDriftSQL, tenantID, stackKey, page.ID, page.Limit)
		return qErr
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) GetDrift(ctx context.Context, tenantID, publicID string) (contracts.DriftFinding, error) {
	var out contracts.DriftFinding
	err := a.inTx(ctx, contracts.SpanDBSelectDriftFindings, tenantID, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = decodeDoc(tx.QueryRowContext(ctx, queries.SelectDriftSQL, tenantID, publicID), driftVersion)
		return notFound(qErr)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveDrift(ctx context.Context, f contracts.DriftFinding, ev *contracts.OutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBUpsertDriftFindings, f.TenantID, func(tx *sql.Tx) error {
		doc, err := json.Marshal(f)
		if err != nil {
			return instrument.FromExternal(err)
		}
		res, err := tx.ExecContext(ctx, queries.UpsertDriftSQL, f.TenantID, f.PublicID, f.StackKey, f.Status, string(doc), f.Version, f.CreatedAt)
		if err = fenced(res, err); err != nil {
			return err
		}
		return optionalOutbox(ctx, tx, ev)
	})
}

type stackScanner interface{ Scan(...any) error }

func scanStack(row stackScanner, st *contracts.Stack, withTenant bool) error {
	dest := []any{&st.Cloud, &st.Status, &st.LockRunID, &st.LockedAt, &st.StateHash, &st.Lineage, &st.ResourceCount, &st.Serial, &st.LastDriftAt, &st.Version}
	if withTenant {
		dest = append([]any{&st.TenantID, &st.Key}, dest...)
	}
	return row.Scan(dest...)
}

func (a *PostgresRepositoryAdapter) GetStack(ctx context.Context, tenantID, key string) (*contracts.Stack, error) {
	var out *contracts.Stack
	err := a.inTx(ctx, contracts.SpanDBSelectStacks, tenantID, func(tx *sql.Tx) error {
		st := contracts.Stack{TenantID: tenantID, Key: key}
		qErr := scanStack(tx.QueryRowContext(ctx, queries.SelectStackSQL, tenantID, key), &st, false)
		if errors.Is(qErr, sql.ErrNoRows) {
			return nil
		}
		out = &st
		return qErr
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveStack(ctx context.Context, st contracts.Stack) error {
	return a.inTx(ctx, contracts.SpanDBUpsertStacks, st.TenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UpsertStackSQL, st.TenantID, st.Key, st.Cloud, st.Status, st.LockRunID, st.LockedAt, st.StateHash, st.Lineage, st.ResourceCount, st.Serial, st.LastDriftAt)
		return err
	})
}

func (a *PostgresRepositoryAdapter) TryLock(ctx context.Context, tenantID, key, runID string, now time.Time) (bool, error) {
	locked := false
	err := a.inTx(ctx, contracts.SpanDBUpsertStacks, tenantID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.TryLockSQL, tenantID, key, runID, now)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return instrument.FromExternal(err)
		}
		locked = n == 1
		return nil
	})
	return locked, err
}

func (a *PostgresRepositoryAdapter) Unlock(ctx context.Context, tenantID, key, runID string) error {
	return a.inTx(ctx, contracts.SpanDBUpdateStacks, tenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UnlockSQL, tenantID, key, runID)
		return err
	})
}

func (a *PostgresRepositoryAdapter) RecordState(ctx context.Context, tenantID, runID, key string, meta contracts.StateMeta) error {
	return a.inTx(ctx, contracts.SpanDBInsertStateVersions, tenantID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.InsertStateVersionSQL, tenantID, runID+"|"+meta.Hash, runID, key, meta.Hash, meta.Lineage, meta.Serial, meta.ResourceCount)
		return err
	})
}

func (a *PostgresRepositoryAdapter) AppendOutbox(ctx context.Context, ev contracts.OutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBInsertOutbox, ev.TenantID, func(tx *sql.Tx) error { return insertOutbox(ctx, tx, ev) })
}

func (a *PostgresRepositoryAdapter) PlatformActiveRuns(ctx context.Context, expiredBefore, staleBefore time.Time, limit int) ([]contracts.Run, error) {
	var out []contracts.Run
	err := a.inPlatformTx(ctx, contracts.SpanDBSelectRuns, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.PlatformActiveRunsSQL, pq.Array(resumable), contracts.StatusRequested, contracts.StackFrozen,
			contracts.StatusAwaitingApproval, expiredBefore, staleBefore, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			run, dErr := decodeRun(rows)
			if dErr != nil {
				return dErr
			}
			out = append(out, run)
		}
		return rows.Err()
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) PlatformCountActive(ctx context.Context, cloud string) (int, error) {
	n := 0
	err := a.inPlatformTx(ctx, contracts.SpanDBSelectRuns, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.PlatformCountActiveSQL, cloud, pq.Array(lockHolding)).Scan(&n)
	})
	return n, err
}

func (a *PostgresRepositoryAdapter) queryStacks(ctx context.Context, query string, args ...any) ([]contracts.Stack, error) {
	var out []contracts.Stack
	err := a.inPlatformTx(ctx, contracts.SpanDBSelectStacks, func(tx *sql.Tx) error {
		rows, qErr := tx.QueryContext(ctx, query, args...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var st contracts.Stack
			if sErr := scanStack(rows, &st, true); sErr != nil {
				return sErr
			}
			out = append(out, st)
		}
		return rows.Err()
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) PlatformStuckLocks(ctx context.Context, before time.Time) ([]contracts.Stack, error) {
	return a.queryStacks(ctx, queries.PlatformStuckLocksSQL, before)
}

func (a *PostgresRepositoryAdapter) PlatformStacksForDrift(ctx context.Context, before time.Time, limit int) ([]contracts.Stack, error) {
	return a.queryStacks(ctx, queries.PlatformDriftStacksSQL, contracts.StackActive, before, limit)
}

func (a *PostgresRepositoryAdapter) PlatformExpiredResources(ctx context.Context, now time.Time, limit int) ([]contracts.Resource, error) {
	var out []contracts.Resource
	err := a.inPlatformTx(ctx, contracts.SpanDBSelectResources, func(tx *sql.Tx) error {
		var qErr error
		out, qErr = queryDocs(ctx, tx, resourceVersion, queries.PlatformExpiredResourcesSQL, contracts.ResourceActive, now, limit)
		return qErr
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) PlatformFetchUnpublished(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	var out []contracts.OutboxEvent
	err := a.inPlatformTx(ctx, contracts.SpanDBSelectOutbox, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.PlatformFetchOutboxSQL, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev contracts.OutboxEvent
			var payload, trace string
			if sErr := rows.Scan(&ev.TenantID, &ev.ID, &ev.AggregateID, &ev.EventType, &payload, &ev.OccurredAt, &trace); sErr != nil {
				return sErr
			}
			ev.Payload = []byte(payload)
			ev.TraceContext = decodeTrace(trace)
			out = append(out, ev)
		}
		return rows.Err()
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) PlatformMarkPublished(ctx context.Context, id string, now time.Time) error {
	return a.inPlatformTx(ctx, contracts.SpanDBUpdateOutbox, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.PlatformMarkPublishedSQL, id, now)
		return err
	})
}
