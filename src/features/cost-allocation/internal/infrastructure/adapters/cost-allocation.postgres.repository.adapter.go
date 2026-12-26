/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COST ALLOCATION POSTGRES REPOSITORY ADAPTER (V.3 role 11, Invariant A, G-05, D-01)

1. Purpose:
   - Durable RepositoryPort on PostgreSQL. A run and its statement lines are written in one transaction;
     the input snapshot is stored with the result so any run can be replayed (CA-02).
2. Invariants:
   - The connection pool is injected (G-05); queries come from the queries package (D-07).
   - Every transaction sets the platform statement scope for row-level security; the row-level trigger enforces
     immutability and the transition table, so a direct SQL change cannot bypass the rules.
   - SQLSTATE 23505 maps to conflict; the state update is a compare-and-set on the current state.
   - Every call opens a client span; errors map once into PortError kinds (E-01).
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	stderrors "errors"
	"internal-developer-platform/src/infra/effect"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

const (
	costSchema = "cost_allocation"
	costRole   = "svc_cost_allocation"
)

type PostgresRepositoryAdapter struct {
	db *sql.DB
}

func NewPostgresRepositoryAdapter(db *sql.DB) *PostgresRepositoryAdapter {
	return &PostgresRepositoryAdapter{db: db}
}

func mapToPortError(err error) error {
	if err == nil {
		return nil
	}
	if stderrors.Is(err, sql.ErrNoRows) {
		return &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "run not found", Cause: err}
	}
	var pqErr *pq.Error
	if stderrors.As(err, &pqErr) && pqErr.Code == "23505" {
		return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "run already exists", Cause: err}
	}
	return &kernel.PortError{Kind: kernel.PortErrorInternal, Message: "postgres failure", Cause: err}
}

func mapToPublicID() (string, error) {
	raw := make([]byte, 13)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "carun_" + hex.EncodeToString(raw), nil
}

func (a *PostgresRepositoryAdapter) insertLines(ctx context.Context, tx *sql.Tx, run contracts.Run) error {
	for index, line := range run.Result.Lines {
		ids := line.SourceLineIDs
		if ids == nil {
			ids = []string{}
		}
		sources, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, queries.FlowInsertStatementLineNew, run.Input.RunID, index, line.TenantID, line.Kind,
			line.ServiceID, line.CostCenter, line.InvoiceMonth, line.UsageMonth, line.CostType, line.NetMinor,
			line.Currency, string(sources)); err != nil {
			return err
		}
	}
	return nil
}

func (a *PostgresRepositoryAdapter) insertRun(ctx context.Context, tx *sql.Tx, run contracts.Run) error {
	snapshot, err := json.Marshal(run.Input)
	if err != nil {
		return err
	}
	result, err := json.Marshal(run.Result)
	if err != nil {
		return err
	}
	publicID, err := mapToPublicID()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, queries.FlowInsertAllocationRunNew, run.Input.RunID, publicID, run.Result.InvoiceMonth,
		run.Result.Currency, run.Input.Source, run.Result.State, run.Result.RuleVersion, run.Result.InputsHash,
		run.Result.ResultHash, run.Result.AllocatedMinor, run.Result.InvoiceMinor, run.Result.DifferenceMinor,
		string(snapshot), string(result))
	return err
}

func (a *PostgresRepositoryAdapter) SaveRun(ctx context.Context, run contracts.Run) error {
	return observability.WithClientSpan(ctx, "cost_allocation.postgres.save_run", func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, Platform: true})
		if err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		if err := a.insertRun(ctx, tx, run); err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		if err := a.insertLines(ctx, tx, run); err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		if err := insertCostOutboxTx(ctx, tx, costOutboxEvent{tenantID: costRunTenantID(run), aggregateType: "allocation_run", aggregateID: run.Input.RunID, eventType: "AllocationRunSaved", payload: map[string]string{"run_id": run.Input.RunID, "state": string(run.Result.State)}}); err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		return mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func mapRowToRun(snapshot, result []byte) (contracts.Run, error) {
	var run contracts.Run
	if err := json.Unmarshal(snapshot, &run.Input); err != nil {
		return contracts.Run{}, err
	}
	if err := json.Unmarshal(result, &run.Result); err != nil {
		return contracts.Run{}, err
	}
	return run, nil
}

func (a *PostgresRepositoryAdapter) GetRun(ctx context.Context, runID string) (contracts.Run, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.get_run", func(ctx context.Context) (contracts.Run, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, Platform: true})
		if err != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		var snapshot, result []byte
		if err := tx.QueryRowContext(ctx, queries.FlowSelectAllocationRunByID, runID).Scan(&snapshot, &result); err != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(err))
		}
		run, err := mapRowToRun(snapshot, result)
		if err != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(err))
		}
		return run, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func (a *PostgresRepositoryAdapter) UpdateState(ctx context.Context, runID string, from, to contracts.StatementState) (contracts.Run, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.update_state", func(ctx context.Context) (contracts.Run, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, Platform: true})
		if err != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		var snapshot, result []byte
		err = tx.QueryRowContext(ctx, queries.FlowUpdateAllocationRunStateCompareAndSet, runID, string(from), string(to)).Scan(&snapshot, &result)
		if stderrors.Is(err, sql.ErrNoRows) {
			return contracts.Run{}, classifyMissingRunInTx(ctx, tx, runID)
		}
		if err != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(err))
		}
		run, mapErr := mapRowToRun(snapshot, result)
		if mapErr != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(mapErr))
		}
		if err := insertCostOutboxTx(ctx, tx, costOutboxEvent{tenantID: costRunTenantID(run), aggregateType: "allocation_run", aggregateID: run.Input.RunID, eventType: "AllocationRunStateUpdated", payload: map[string]string{"run_id": run.Input.RunID, "from": string(from), "to": string(to)}}); err != nil {
			return contracts.Run{}, mapToPortError(instrument.FromExternal(err))
		}
		return run, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func classifyMissingRunInTx(ctx context.Context, tx *sql.Tx, runID string) error {
	var exists int
	err := tx.QueryRowContext(ctx, queries.FlowSelectAllocationRunExistsByID, runID).Scan(&exists)
	if stderrors.Is(err, sql.ErrNoRows) {
		return &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "run not found"}
	}
	if err != nil {
		return mapToPortError(instrument.FromExternal(err))
	}
	return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "state changed concurrently"}
}

func (a *PostgresRepositoryAdapter) ListPublishedLines(ctx context.Context, tenantID string) ([]contracts.StatementLine, error) {
	return a.ListPublishedLinesPage(ctx, tenantID, "", 100)
}

func (a *PostgresRepositoryAdapter) ListPublishedLinesPage(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.StatementLine, error) {
	if limit <= 0 {
		limit = 50
	}
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.list_published_lines", func(ctx context.Context) ([]contracts.StatementLine, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, queries.FlowSelectPublishedStatementLinesPageByTenant, tenantID, cursor, limit)
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = rows.Close() }()
		lines, err := mapPagedRowsToLines(rows)
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		return lines, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func mapPagedRowsToLines(rows *sql.Rows) ([]contracts.StatementLine, error) {
	lines := []contracts.StatementLine{}
	for rows.Next() {
		var line contracts.StatementLine
		var sources []byte
		if err := rows.Scan(&line.Kind, &line.TenantID, &line.ServiceID, &line.CostCenter, &line.InvoiceMonth,
			&line.UsageMonth, &line.CostType, &line.NetMinor, &line.Currency, &sources, &line.Cursor); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(sources, &line.SourceLineIDs); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

func mapRowsToLines(rows *sql.Rows) ([]contracts.StatementLine, error) {
	lines := []contracts.StatementLine{}
	for rows.Next() {
		var line contracts.StatementLine
		var sources []byte
		if err := rows.Scan(&line.Kind, &line.TenantID, &line.ServiceID, &line.CostCenter, &line.InvoiceMonth,
			&line.UsageMonth, &line.CostType, &line.NetMinor, &line.Currency, &sources); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(sources, &line.SourceLineIDs); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, rows.Err()
}

func (a *PostgresRepositoryAdapter) ResolveTenantBillingAccount(ctx context.Context, tenantID string) (string, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.resolve_billing_account", func(ctx context.Context) (string, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return "", mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		var acct string
		if err := tx.QueryRowContext(ctx, queries.FlowSelectTenantBillingAccount, tenantID).Scan(&acct); err != nil {
			return "", mapToPortError(instrument.FromExternal(err))
		}
		return acct, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func (a *PostgresRepositoryAdapter) UpsertTenantBillingAccount(ctx context.Context, tenantID string, billingAccountID string) error {
	return observability.WithClientSpan(ctx, "cost_allocation.postgres.upsert_billing_account", func(ctx context.Context) error {
		id, err := mapToPublicID()
		if err != nil {
			return instrument.FromExternal(err)
		}
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.FlowUpsertTenantBillingAccount, tenantID, id, billingAccountID); err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		if err := insertCostOutboxTx(ctx, tx, costOutboxEvent{tenantID: tenantID, aggregateType: "tenant_billing_account", aggregateID: tenantID, eventType: "TenantBillingAccountUpserted", payload: map[string]string{"tenant_id": tenantID, "billing_account_id": billingAccountID}}); err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		return mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func costRunTenantID(run contracts.Run) string {
	for _, line := range run.Result.Lines {
		if line.TenantID != "" {
			return line.TenantID
		}
	}
	for _, req := range run.Input.Requests {
		if req.TenantID != "" {
			return req.TenantID
		}
	}
	for _, proj := range run.Input.Projects {
		if proj.TenantID != "" {
			return proj.TenantID
		}
	}
	return "platform"
}

type costOutboxEvent struct {
	tenantID      string
	aggregateType string
	aggregateID   string
	eventType     string
	payload       any
}

func insertCostOutboxTx(ctx context.Context, tx *sql.Tx, evt costOutboxEvent) error {
	return instrument.SpanWithDepth(ctx, "cost_allocation.outbox.append", instrument.D3, func(ctx context.Context) error {
		id, err := mapToPublicID()
		if err != nil {
			return instrument.FromExternal(err)
		}
		payload, err := json.Marshal(evt.payload)
		if err != nil {
			return instrument.FromExternal(err)
		}
		_, err = tx.ExecContext(ctx, queries.FlowInsertCostOutbox, evt.tenantID, id, evt.aggregateType, evt.aggregateID, evt.eventType, string(payload))
		return instrument.FromExternal(err)
	})
}
