/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES OFFBOARDING STORE (V.3 role 11)

 1. Role:
    - Persists offboarding records and finds due ones across tenants under the platform worker scope.
 2. Invariants:
    - Versioned writes; cross-tenant access is read only; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
)

func scanOffboarding(rows *sql.Rows) (contracts.Offboarding, error) {
	var o contracts.Offboarding
	var transfers []byte
	err := rows.Scan(&o.ID, &o.UserID, &o.Status, &o.ExecuteAt, &transfers, &o.FailedStep, &o.Failure, &o.CancelReason, &o.CreatedBy, &o.Version)
	if err == nil {
		err = json.Unmarshal(transfers, &o.Transfers)
	}
	return o, err
}

func (a *PostgresRepositoryAdapter) GetOffboarding(ctx context.Context, tenantID, userID string) (*contracts.Offboarding, error) {
	found, err := listRows(ctx, a, rowQuery{tenantID, "db.select identity_offboardings", queries.SelectOffboarding, []any{tenantID, userID}}, scanOffboarding)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	found[0].TenantID = tenantID
	return &found[0], nil
}

func (a *PostgresRepositoryAdapter) SaveOffboarding(ctx context.Context, o contracts.Offboarding) (int64, bool, error) {
	transfers, err := json.Marshal(o.Transfers)
	if err != nil {
		return 0, false, instrument.FromExternal(err)
	}
	return a.versionedWrite(ctx, o.TenantID, "db.upsert identity_offboardings", queries.UpsertOffboarding,
		o.TenantID, o.ID, o.UserID, o.Status, o.ExecuteAt, string(transfers), o.CreatedBy)
}

func (a *PostgresRepositoryAdapter) UpdateOffboarding(ctx context.Context, o contracts.Offboarding) (int64, bool, error) {
	return a.versionedWrite(ctx, o.TenantID, "db.update identity_offboardings", queries.UpdateOffboarding,
		o.TenantID, o.UserID, o.Status, o.FailedStep, o.Failure, o.CancelReason, o.Version)
}

func (a *PostgresRepositoryAdapter) DueOffboardings(ctx context.Context) ([]contracts.Offboarding, error) {
	out := []contracts.Offboarding{}
	err := instrument.HelperSpan(ctx, "db.select identity_offboardings_due", func(ctx context.Context) error {
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return instrument.FromExternal(mapPGError(err))
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, queries.RelayReadScope); err != nil {
			return instrument.FromExternal(mapPGError(err))
		}
		out, err = scanDue(ctx, tx)
		return err
	})
	return out, err
}

func scanDue(ctx context.Context, tx *sql.Tx) ([]contracts.Offboarding, error) {
	out := []contracts.Offboarding{}
	rows, err := tx.QueryContext(ctx, queries.SelectDueOffboardings)
	if err != nil {
		return out, instrument.FromExternal(mapPGError(err))
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var o contracts.Offboarding
		if err := rows.Scan(&o.TenantID, &o.UserID); err != nil {
			return out, instrument.FromExternal(mapPGError(err))
		}
		out = append(out, o)
	}
	return out, instrument.FromExternal(mapPGError(rows.Err()))
}

func (a *PostgresRepositoryAdapter) GetMemberTitle(ctx context.Context, tenantID, userID string) (title, managerID string, err error) {
	found, err := listRows(ctx, a, rowQuery{tenantID, "db.select identity_member_profiles", queries.SelectMemberTitle, []any{tenantID, userID}},
		func(rows *sql.Rows) ([2]string, error) {
			var pair [2]string
			scanErr := rows.Scan(&pair[0], &pair[1])
			return pair, scanErr
		})
	if err != nil || len(found) == 0 {
		return "", "", err
	}
	return found[0][0], found[0][1], nil
}
