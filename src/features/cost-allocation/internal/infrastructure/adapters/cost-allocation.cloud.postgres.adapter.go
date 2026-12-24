/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLOUD COST POSTGRES REPOSITORY ADAPTER (D-01, DC-72)

 1. Role:
    - PostgreSQL implementation of CloudCostRepositoryPort backed by cost_allocation.cloud_cost_records
    and cost_allocation.cloud_budgets under FORCE ROW LEVEL SECURITY.
 2. Invariants:
    - Every call executes inside a tenant-scoped transaction (db.BeginFeatureTx) setting app.current_tenant_id.
    - Functions stay <= 30 lines total; zero inline comments below header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stderrors "errors"
	"internal-developer-platform/src/infra/effect"
	"time"

	"internal-developer-platform/src/features/cost-allocation/internal/contracts"
	"internal-developer-platform/src/features/cost-allocation/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type PostgresCloudCostAdapter struct {
	db *sql.DB
}

func NewPostgresCloudCostAdapter(pool *sql.DB) *PostgresCloudCostAdapter {
	return &PostgresCloudCostAdapter{db: pool}
}

func (a *PostgresCloudCostAdapter) ListCloudCostRecords(ctx context.Context, tenantID, from, to, provider string) ([]contracts.CloudCostRecord, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.list_cloud_costs", func(ctx context.Context) ([]contracts.CloudCostRecord, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		rows, qErr := tx.QueryContext(ctx, queries.FlowSelectCloudCostRecordsByWindow, tenantID, from, to, provider)
		if qErr != nil {
			return nil, mapToPortError(instrument.FromExternal(qErr))
		}
		defer func() { _ = rows.Close() }()
		return scanCloudCostRows(tx, rows)
	})
}

func scanCloudCostRows(tx *sql.Tx, rows *sql.Rows) ([]contracts.CloudCostRecord, error) {
	out := make([]contracts.CloudCostRecord, 0)
	for rows.Next() {
		rec, err := scanOneCloudCostRow(rows)
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, mapToPortError(instrument.FromExternal(err))
	}
	return out, mapToPortError(instrument.FromExternal(tx.Commit()))
}

func scanOneCloudCostRow(rows *sql.Rows) (contracts.CloudCostRecord, error) {
	var rec contracts.CloudCostRecord
	var exportedAt time.Time
	err := rows.Scan(&rec.ID, &rec.TenantID, &rec.UsageDate, &rec.Provider, &rec.AccountID, &rec.ConnectionID,
		&rec.ProjectID, &rec.ProjectName, &rec.ResourceID, &rec.ProviderResourceID, &rec.ResourceType,
		&rec.ServiceName, &rec.CostMinor, &rec.Currency, &rec.ExportSource, &exportedAt)
	if err == nil {
		rec.LastBillingExportAt = exportedAt.UTC().Format(time.RFC3339)
	}
	return rec, err
}

func (a *PostgresCloudCostAdapter) ListCloudBudgets(ctx context.Context, tenantID, status string) ([]contracts.BudgetRecord, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.list_budgets", func(ctx context.Context) ([]contracts.BudgetRecord, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		rows, qErr := tx.QueryContext(ctx, queries.FlowSelectCloudBudgets, tenantID, status)
		if qErr != nil {
			return nil, mapToPortError(instrument.FromExternal(qErr))
		}
		defer func() { _ = rows.Close() }()
		return scanBudgetRows(tx, rows)
	})
}

func scanBudgetRows(tx *sql.Tx, rows *sql.Rows) ([]contracts.BudgetRecord, error) {
	out := make([]contracts.BudgetRecord, 0)
	for rows.Next() {
		rec, err := scanBudgetRecord(rows)
		if err != nil {
			return nil, mapToPortError(instrument.FromExternal(err))
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, mapToPortError(instrument.FromExternal(err))
	}
	return out, mapToPortError(instrument.FromExternal(tx.Commit()))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBudgetRecord(s rowScanner) (contracts.BudgetRecord, error) {
	var rec contracts.BudgetRecord
	var thRaw, chRaw []byte
	var evalAt, createdAt, updatedAt time.Time
	err := s.Scan(&rec.TenantID, &rec.BudgetID, &rec.Name, &rec.Scope.Type, &rec.Scope.ScopeID,
		&rec.AmountMinor, &rec.Currency, &rec.Period, &thRaw, &chRaw, &rec.Status, &rec.CurrentSpendMinor,
		&evalAt, &rec.Version, &createdAt, &updatedAt)
	if err != nil {
		return contracts.BudgetRecord{}, err
	}
	if err := stderrors.Join(json.Unmarshal(thRaw, &rec.Thresholds), json.Unmarshal(chRaw, &rec.NotificationChannels)); err != nil {
		return contracts.BudgetRecord{}, err
	}
	rec.LastEvaluatedAt = evalAt.UTC().Format(time.RFC3339)
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func (a *PostgresCloudCostAdapter) GetCloudBudget(ctx context.Context, tenantID, budgetID string) (contracts.BudgetRecord, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.get_budget", func(ctx context.Context) (contracts.BudgetRecord, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return contracts.BudgetRecord{}, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		rec, sErr := scanBudgetRecord(tx.QueryRowContext(ctx, queries.FlowSelectCloudBudgetByID, tenantID, budgetID))
		if sErr != nil {
			return contracts.BudgetRecord{}, mapToPortError(instrument.FromExternal(sErr))
		}
		return rec, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func (a *PostgresCloudCostAdapter) CreateCloudBudget(ctx context.Context, rec contracts.BudgetRecord) (contracts.BudgetRecord, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.create_budget", func(ctx context.Context) (contracts.BudgetRecord, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: rec.TenantID})
		if err != nil {
			return contracts.BudgetRecord{}, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		return insertBudgetInTx(ctx, tx, rec)
	})
}

func insertBudgetInTx(ctx context.Context, tx *sql.Tx, rec contracts.BudgetRecord) (contracts.BudgetRecord, error) {
	thRaw, _ := json.Marshal(rec.Thresholds)
	chRaw, _ := json.Marshal(rec.NotificationChannels)
	var createdAt, updatedAt time.Time
	err := tx.QueryRowContext(ctx, queries.FlowInsertCloudBudget, rec.TenantID, rec.BudgetID, rec.Name, rec.Scope.Type,
		rec.Scope.ScopeID, rec.AmountMinor, rec.Currency, rec.Period, string(thRaw), string(chRaw), rec.Status,
		rec.CurrentSpendMinor, time.Now().UTC()).Scan(&rec.Version, &createdAt, &updatedAt)
	if err != nil {
		return contracts.BudgetRecord{}, mapToPortError(instrument.FromExternal(err))
	}
	rec.CreatedAt, rec.UpdatedAt = createdAt.UTC().Format(time.RFC3339), updatedAt.UTC().Format(time.RFC3339)
	return rec, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudCostAdapter) UpdateCloudBudget(ctx context.Context, rec contracts.BudgetRecord, expectedVersion int64) (contracts.BudgetRecord, error) {
	return observability.RunTracedClient(ctx, "cost_allocation.postgres.update_budget", func(ctx context.Context) (contracts.BudgetRecord, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: rec.TenantID})
		if err != nil {
			return contracts.BudgetRecord{}, mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		return updateBudgetInTx(ctx, tx, rec, expectedVersion)
	})
}

func updateBudgetInTx(ctx context.Context, tx *sql.Tx, rec contracts.BudgetRecord, expectedVersion int64) (contracts.BudgetRecord, error) {
	thRaw, _ := json.Marshal(rec.Thresholds)
	chRaw, _ := json.Marshal(rec.NotificationChannels)
	var createdAt, updatedAt time.Time
	err := tx.QueryRowContext(ctx, queries.FlowUpdateCloudBudgetCAS, rec.TenantID, rec.BudgetID, expectedVersion, rec.Name,
		rec.AmountMinor, rec.Currency, string(thRaw), string(chRaw), rec.Status, rec.CurrentSpendMinor, time.Now().UTC()).
		Scan(&rec.Version, &createdAt, &updatedAt)
	if stderrors.Is(err, sql.ErrNoRows) {
		return contracts.BudgetRecord{}, classifyMissingBudget(ctx, tx, rec.TenantID, rec.BudgetID)
	}
	if err != nil {
		return contracts.BudgetRecord{}, mapToPortError(instrument.FromExternal(err))
	}
	rec.CreatedAt, rec.UpdatedAt = createdAt.UTC().Format(time.RFC3339), updatedAt.UTC().Format(time.RFC3339)
	return rec, mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
}

func (a *PostgresCloudCostAdapter) DeleteCloudBudget(ctx context.Context, tenantID, budgetID string, expectedVersion int64) error {
	return observability.WithClientSpan(ctx, "cost_allocation.postgres.delete_budget", func(ctx context.Context) error {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: costSchema, Role: costRole, TenantID: tenantID})
		if err != nil {
			return mapToPortError(instrument.FromExternal(err))
		}
		defer func() { _ = tx.Rollback() }()
		res, dErr := tx.ExecContext(ctx, queries.FlowDeleteCloudBudgetCAS, tenantID, budgetID, expectedVersion)
		if dErr != nil {
			return mapToPortError(instrument.FromExternal(dErr))
		}
		n, rErr := res.RowsAffected()
		if rErr != nil {
			return mapToPortError(instrument.FromExternal(rErr))
		}
		if n == 0 {
			return classifyMissingBudget(ctx, tx, tenantID, budgetID)
		}
		return mapToPortError(instrument.FromExternal(effect.Commit(ctx, tx)))
	})
}

func classifyMissingBudget(ctx context.Context, tx *sql.Tx, tenantID, budgetID string) error {
	var marker int
	if err := tx.QueryRowContext(ctx, queries.FlowExistsCloudBudget, tenantID, budgetID).Scan(&marker); stderrors.Is(err, sql.ErrNoRows) {
		return &kernel.PortError{Kind: kernel.PortErrorNotFound, Message: "cloud budget not found"}
	} else if err != nil {
		return mapToPortError(instrument.FromExternal(err))
	}
	return &kernel.PortError{Kind: kernel.PortErrorConflict, Message: "budget version mismatch"}
}
