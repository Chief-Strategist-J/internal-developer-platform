/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CONNECTOR ACCESS POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Allowed hosts (global, no tenant column), token bindings (FORCE RLS), and the platform-scoped approval queue.
*/
package adapters

import (
	"context"
	"database/sql"

	"internal-developer-platform/src/features/infrastructure-as-code/internal/contracts"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/infrastructure-as-code/internal/infrastructure/queries"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (a *PostgresRepositoryAdapter) ListPendingApprovals(ctx context.Context, lastID string, limit int) ([]contracts.CloudConnection, error) {
	items := []contracts.CloudConnection{}
	err := a.inPlatformTx(ctx, contracts.SpanDBSelectCloudConnections, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListPendingApprovalsSQL, lastID, limit+1)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var c contracts.CloudConnection
			if err := rows.Scan(&c.TenantID, &c.ConnectionID, &c.Name, &c.Provider, &c.AuthType, &c.Status, &c.AccountID, &c.RoleARN,
				&c.ProjectID, &c.ServiceAccount, &c.CredentialReference, &c.AzureTenantID, &c.ClientID, &c.SubscriptionID, &c.CreatedBy, &c.Version); err != nil {
				return mapProgSQLError(err)
			}
			items = append(items, c)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) ListAllowedHosts(ctx context.Context, tenantID string) ([]contracts.AllowedHost, error) {
	items := []contracts.AllowedHost{}
	err := a.inTx(ctx, contracts.SpanDBSelectCloudConnections, tenantID, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListAllowedHostsSQL, contracts.ConnectorHostsLimit)
		if err != nil {
			return mapProgSQLError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var h contracts.AllowedHost
			if err := rows.Scan(&h.Host, &h.CreatedBy, &h.CreatedAt); err != nil {
				return mapProgSQLError(err)
			}
			items = append(items, h)
		}
		return mapProgSQLError(rows.Err())
	})
	return items, err
}

func (a *PostgresRepositoryAdapter) AddAllowedHost(ctx context.Context, tenantID string, host contracts.AllowedHost, evt ports.ProgramOutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBUpdateCloudConnections, tenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertAllowedHostSQL, host.Host, host.CreatedBy, host.CreatedAt); err != nil {
			return mapProgSQLError(err)
		}
		return insertProgOutbox(ctx, tx, tenantID, evt, host.CreatedAt)
	})
}

func (a *PostgresRepositoryAdapter) DeleteAllowedHost(ctx context.Context, tenantID, host string, evt ports.ProgramOutboxEvent) error {
	return a.inTx(ctx, contracts.SpanDBUpdateCloudConnections, tenantID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, queries.DeleteAllowedHostSQL, host)
		if err != nil {
			return mapProgSQLError(err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return sharederrors.NewNotFoundError("allowed host not found")
		}
		return insertProgOutbox(ctx, tx, tenantID, evt, evt.At)
	})
}

func (a *PostgresRepositoryAdapter) BindTokenOrigin(ctx context.Context, tenantID, reference, origin string) (string, error) {
	var bound string
	err := a.inTx(ctx, contracts.SpanDBUpdateCloudConnections, tenantID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.InsertTokenBindingSQL, tenantID, reference, origin); err != nil {
			return mapProgSQLError(err)
		}
		return mapProgSQLError(tx.QueryRowContext(ctx, queries.SelectTokenBindingSQL, tenantID, reference).Scan(&bound))
	})
	return bound, err
}

func (a *PostgresRepositoryAdapter) TokenInUse(ctx context.Context, tenantID, reference, exceptConnectionID string) (bool, error) {
	var users int
	err := a.inTx(ctx, contracts.SpanDBSelectCloudConnections, tenantID, func(tx *sql.Tx) error {
		return mapProgSQLError(tx.QueryRowContext(ctx, queries.CountTokenUsersSQL, tenantID, reference, exceptConnectionID).Scan(&users))
	})
	return users > 0, err
}
