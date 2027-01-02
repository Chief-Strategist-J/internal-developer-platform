package adapters

import (
	"context"
	"database/sql"
	stdErrors "errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacQueries "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

func (a *PostgresRBACAdapter) accessTx(ctx context.Context, op, tenantID string, fn func(ctx context.Context, tx *sql.Tx) error) error {
	return instrument.ClientSpan(ctx, "postgres.rbac."+op, func(ctx context.Context) error {
		err := a.withFeatureTx(ctx, tenantID, func(tx *sql.Tx) error { return fn(ctx, tx) })
		if err == nil {
			return nil
		}
		var pqErr *pq.Error
		if stdErrors.As(err, &pqErr) && string(pqErr.Code) == pqUniqueViolation {
			return errors.NewConflictError("you already have an open request for this access")
		}
		return instrument.FromExternal(fmt.Errorf("failed to %s: %w", op, err))
	}, attribute.String("tenant_id", tenantID))
}

func affectedRows(ctx context.Context, tx *sql.Tx, query string, args ...any) (int64, error) {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func scanRows[T any](ctx context.Context, tx *sql.Tx, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanAccessRequest(rows *sql.Rows) (rbacContracts.AccessRequest, error) {
	var r rbacContracts.AccessRequest
	err := rows.Scan(&r.ID, &r.RequesterID, &r.CurrentRoles, &r.RoleName, &r.Target, &r.Reason, &r.DurationSeconds,
		&r.Status, &r.DecidedBy, &r.DecidedAt, &r.DecisionReason, &r.ExpiresAt, &r.Version, &r.CreatedAt)
	return r, err
}

func (a *PostgresRBACAdapter) GetAccessRequest(ctx context.Context, tenantID, id string) (rbacContracts.AccessRequest, error) {
	var found []rbacContracts.AccessRequest
	err := a.accessTx(ctx, "get_access_request", tenantID, func(ctx context.Context, tx *sql.Tx) (err error) {
		found, err = scanRows(ctx, tx, scanAccessRequest, rbacQueries.FlowGetAccessRequest, tenantID, id)
		return err
	})
	if err != nil {
		return rbacContracts.AccessRequest{}, err
	}
	if len(found) == 0 {
		return rbacContracts.AccessRequest{}, errors.NewNotFoundError("access request not found")
	}
	return found[0], nil
}

func (a *PostgresRBACAdapter) ListAccessRequests(ctx context.Context, tenantID, requesterID, status, cursor string, limit int) (out []rbacContracts.AccessRequest, err error) {
	err = a.accessTx(ctx, "list_access_requests", tenantID, func(ctx context.Context, tx *sql.Tx) (err error) {
		out, err = scanRows(ctx, tx, scanAccessRequest, rbacQueries.FlowListAccessRequests, tenantID, requesterID, status, cursor, limit)
		return err
	})
	return out, err
}

func (a *PostgresRBACAdapter) CountAccessRequests(ctx context.Context, tenantID, requesterID string) (map[string]int, error) {
	out := map[string]int{}
	err := a.accessTx(ctx, "count_access_requests", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		_, err := scanRows(ctx, tx, func(rows *sql.Rows) (string, error) {
			var status string
			var n int
			err := rows.Scan(&status, &n)
			out[status] = n
			return status, err
		}, rbacQueries.FlowCountAccessRequests, tenantID, requesterID)
		return err
	})
	return out, err
}

func (a *PostgresRBACAdapter) InsertAccessRequest(ctx context.Context, tenantID string, r rbacContracts.AccessRequest) error {
	return a.accessTx(ctx, "insert_access_request", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, rbacQueries.FlowExpireAccessRequests, tenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, rbacQueries.FlowInsertAccessRequest, r.ID, tenantID, r.RequesterID, r.CurrentRoles,
			r.RoleName, r.Target, r.Reason, r.DurationSeconds, r.ExpiresAt, r.CreatedAt)
		return err
	})
}

func (a *PostgresRBACAdapter) DecideAccessRequest(ctx context.Context, tenantID, id, status, actor, reason string, version int64) (changed bool, err error) {
	err = a.accessTx(ctx, "decide_access_request", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		n, err := affectedRows(ctx, tx, rbacQueries.FlowDecideAccessRequest, tenantID, id, status, actor, reason, version)
		changed = n == 1
		return err
	})
	return changed, err
}

func (a *PostgresRBACAdapter) GetAccessSettings(ctx context.Context, tenantID string) (out rbacContracts.AccessSettings, err error) {
	err = a.accessTx(ctx, "get_access_settings", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, rbacQueries.FlowGetAccessSettings, tenantID).
			Scan(&out.RequestExpiryDays, &out.GuestMaxLifetimeDays, &out.EndingSoonDays, &out.UndoWindowMinutes, &out.Version)
		if stdErrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return out, err
}

func (a *PostgresRBACAdapter) SaveAccessSettings(ctx context.Context, tenantID, actor string, in rbacContracts.AccessSettings) (changed bool, err error) {
	err = a.accessTx(ctx, "save_access_settings", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		n, err := affectedRows(ctx, tx, rbacQueries.FlowSaveAccessSettings, tenantID, in.RequestExpiryDays,
			in.GuestMaxLifetimeDays, in.EndingSoonDays, in.UndoWindowMinutes, actor, in.Version)
		changed = n == 1
		return err
	})
	return changed, err
}

// ListGuestGrants returns every row when limit is zero.
func (a *PostgresRBACAdapter) ListGuestGrants(ctx context.Context, tenantID, cursor string, limit int) (out []rbacContracts.GuestGrant, err error) {
	err = a.accessTx(ctx, "list_guest_grants", tenantID, func(ctx context.Context, tx *sql.Tx) (err error) {
		out, err = scanRows(ctx, tx, func(rows *sql.Rows) (g rbacContracts.GuestGrant, err error) {
			err = rows.Scan(&g.ID, &g.SubjectID, &g.TargetNamespace, &g.Role, &g.Status, &g.ExpiresAt, &g.RevokedBy, &g.CreatedAt, &g.UpdatedAt, &g.Version)
			return g, err
		}, rbacQueries.FlowListGuestGrants, tenantID, string(rbacContracts.RolePlatformAdmin), cursor,
			sql.NullInt64{Int64: int64(limit), Valid: limit > 0})
		return err
	})
	return out, err
}

func (a *PostgresRBACAdapter) ExtendGrant(ctx context.Context, tenantID, batchID, actor string, g rbacContracts.GuestGrant, next time.Time, undoUntil *time.Time) (changed bool, err error) {
	err = a.accessTx(ctx, "extend_grant", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		n, err := affectedRows(ctx, tx, rbacQueries.FlowExtendGrant, tenantID, g.ID, next, g.Version)
		if err != nil || n == 0 {
			return err
		}
		changed = true
		_, err = tx.ExecContext(ctx, rbacQueries.FlowInsertGrantExtension, batchID, g.ID, tenantID, g.ExpiresAt, next, actor, undoUntil)
		return err
	})
	return changed, err
}

func (a *PostgresRBACAdapter) UndoExtensions(ctx context.Context, tenantID, batchID string) (restored int64, err error) {
	err = a.accessTx(ctx, "undo_extensions", tenantID, func(ctx context.Context, tx *sql.Tx) (err error) {
		restored, err = affectedRows(ctx, tx, rbacQueries.FlowUndoGrantExtensions, tenantID, batchID)
		return err
	})
	return restored, err
}

func (a *PostgresRBACAdapter) RevokeGuestGrant(ctx context.Context, tenantID, id, actor string) (changed bool, err error) {
	err = a.accessTx(ctx, "revoke_guest_grant", tenantID, func(ctx context.Context, tx *sql.Tx) error {
		n, err := affectedRows(ctx, tx, rbacQueries.FlowRevokeGuestGrant, tenantID, id, actor, string(rbacContracts.RolePlatformAdmin))
		changed = n == 1
		return err
	})
	return changed, err
}
