package adapters

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/effect"
)

type PostgresWebhookSecretAdapter struct{ db *sql.DB }

func NewPostgresWebhookSecretAdapter(db *sql.DB) *PostgresWebhookSecretAdapter {
	return &PostgresWebhookSecretAdapter{db: db}
}

func (a *PostgresWebhookSecretAdapter) inTx(ctx context.Context, tenantID string, platform bool, fn func(*sql.Tx) error) error {
	tx, err := beginGitOpsTx(ctx, a.db, tenantID, platform)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return effect.Commit(ctx, tx)
}

// Find returns a zero record when the tenant never saved a secret.
func (a *PostgresWebhookSecretAdapter) Find(ctx context.Context, tenantID string) (contracts.WebhookSecretRecord, error) {
	var r contracts.WebhookSecretRecord
	err := a.inTx(ctx, tenantID, false, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.WebhookSecretFind, tenantID).Scan(&r.TenantID, &r.SecretRef, &r.Version, &r.UpdatedAt)
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	})
	return r, err
}

// List reads across tenants: the webhook's signature, not the caller, names the tenant.
func (a *PostgresWebhookSecretAdapter) List(ctx context.Context) ([]contracts.WebhookSecretRecord, error) {
	var out []contracts.WebhookSecretRecord
	err := a.inTx(ctx, "", true, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.WebhookSecretList)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var r contracts.WebhookSecretRecord
			if err := rows.Scan(&r.TenantID, &r.SecretRef); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// Write stores ref if the row is still at version (0: none saved); an empty ref removes. False means it moved.
func (a *PostgresWebhookSecretAdapter) Write(ctx context.Context, tenantID, ref string, version int64) (bool, error) {
	var changed int64
	err := a.inTx(ctx, tenantID, false, func(tx *sql.Tx) error {
		var res sql.Result
		var err error
		if version == 0 {
			res, err = tx.ExecContext(ctx, queries.WebhookSecretCreate, tenantID, ref)
		} else {
			res, err = tx.ExecContext(ctx, queries.WebhookSecretReplace, tenantID, ref, version)
		}
		if err != nil {
			return err
		}
		changed, err = res.RowsAffected()
		return err
	})
	return changed == 1, err
}
