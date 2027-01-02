/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PLATFORM AUDIT TRAIL SUMMARY AND RETENTION POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Counts a tenant's ledger by category and reads and saves its retention setting under row level security.
 2. Invariants:
    - Save is compare-and-swap on the stored version: version 0 inserts, a higher version updates only the row the caller saw.
    - A tenant without a row has no retention setting; no default is ever written.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"

	"internal-developer-platform/src/features/platform-audit-trail/internal/contracts"
	"internal-developer-platform/src/features/platform-audit-trail/internal/infrastructure/queries"
)

func (a *PostgresAdapter) Summarize(ctx context.Context, tenantID string, hideSensitive bool) (contracts.Summary, error) {
	return traced(ctx, a.timeout, dbSpan{"summarize", "db.select audit_events"}, func(ctx context.Context) (out contracts.Summary, err error) {
		err = a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, qErr := tx.QueryContext(ctx, queries.FlowSummarizeAuditEvents, tenantID, hideSensitive)
			if qErr != nil {
				return mapError(qErr)
			}
			out, qErr = scanSummary(rows)
			return qErr
		})
		return out, err
	})
}

func scanSummary(rows *sql.Rows) (contracts.Summary, error) {
	defer rows.Close()
	out := contracts.Summary{Categories: []contracts.CategoryCount{}}
	for rows.Next() {
		var c contracts.CategoryCount
		var sensitive int64
		if err := rows.Scan(&c.Category, &c.Count, &sensitive); err != nil {
			return out, mapError(err)
		}
		out.Total += c.Count
		out.Sensitive += sensitive
		if c.Category != "" {
			out.Categories = append(out.Categories, c)
		}
	}
	return out, mapError(rows.Err())
}

func (a *PostgresAdapter) GetRetention(ctx context.Context, tenantID string) (contracts.RetentionSetting, error) {
	return traced(ctx, a.timeout, dbSpan{"get_retention", "db.select retention_settings"}, func(ctx context.Context) (contracts.RetentionSetting, error) {
		out := contracts.RetentionSetting{TenantID: tenantID}
		err := a.withTenantTx(ctx, tenantID, func(tx *sql.Tx) error {
			scanErr := tx.QueryRowContext(ctx, queries.FlowSelectRetention, tenantID).Scan(&out.Days, &out.Version)
			if errors.Is(scanErr, sql.ErrNoRows) {
				return nil
			}
			return mapError(scanErr)
		})
		return out, err
	})
}

func (a *PostgresAdapter) SaveRetention(ctx context.Context, tx *sql.Tx, s contracts.RetentionSetting) error {
	_, err := traced(ctx, a.timeout, dbSpan{"save_retention", "db.upsert retention_settings"}, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, saveRetention(ctx, tx, s)
	})
	return err
}

func saveRetention(ctx context.Context, tx *sql.Tx, s contracts.RetentionSetting) error {
	var res sql.Result
	var err error
	if s.Version == 0 {
		res, err = tx.ExecContext(ctx, queries.FlowInsertRetention, s.TenantID, s.Days)
	} else {
		res, err = tx.ExecContext(ctx, queries.FlowUpdateRetention, s.TenantID, s.Days, s.Version)
	}
	if err != nil {
		return mapError(err)
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return contracts.ErrRetentionStale
	}
	return mapError(err)
}
