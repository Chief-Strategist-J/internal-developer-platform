package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	stdErrors "errors"
	"fmt"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	rbacContracts "internal-developer-platform/src/features/role-based-access-control/internal/contracts"
	rbacQueries "internal-developer-platform/src/features/role-based-access-control/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	pqUniqueViolation     = "23505"
	pqForeignKeyViolation = "23503"
	pqStringTooLong       = "22001"
)

func (a *PostgresRBACAdapter) ListRoles(ctx context.Context, tenantID string) ([]rbacContracts.RoleRecord, error) {
	return instrument.ClientSpanResult(ctx, "postgres.rbac.list_roles", func(ctx context.Context) ([]rbacContracts.RoleRecord, error) {
		var roles []rbacContracts.RoleRecord
		err := a.withFeatureTx(ctx, tenantID, func(tx *sql.Tx) error {
			holders, err := queryRoleHolders(ctx, tx, tenantID)
			if err != nil {
				return err
			}
			rows, err := tx.QueryContext(ctx, rbacQueries.FlowListRoles, tenantID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var role rbacContracts.RoleRecord
				var raw []byte
				if err := rows.Scan(&role.Name, &raw, &role.DisplayName, &role.Description, &role.BuiltIn, &role.Version); err != nil {
					return err
				}
				if err := json.Unmarshal(raw, &role.Permissions); err != nil {
					return fmt.Errorf("failed to unmarshal permissions for role %s: %w", role.Name, err)
				}
				role.Holders = append([]string{}, holders[role.Name]...)
				roles = append(roles, role)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to list roles: %w", err))
		}
		return roles, nil
	}, attribute.String("tenant_id", tenantID))
}

func queryRoleHolders(ctx context.Context, tx *sql.Tx, tenantID string) (map[rbacContracts.RoleName][]string, error) {
	rows, err := tx.QueryContext(ctx, rbacQueries.FlowListRoleHolders, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	holders := map[rbacContracts.RoleName][]string{}
	for rows.Next() {
		var role rbacContracts.RoleName
		var subject string
		if err := rows.Scan(&role, &subject); err != nil {
			return nil, err
		}
		holders[role] = append(holders[role], subject)
	}
	return holders, rows.Err()
}

func (a *PostgresRBACAdapter) InsertRole(ctx context.Context, tenantID string, role rbacContracts.RoleRecord) error {
	raw, err := json.Marshal(role.Permissions)
	if err != nil {
		return err
	}
	return a.writeRole(ctx, "postgres.rbac.insert_role", tenantID, rbacQueries.FlowInsertRole,
		role.Name, tenantID, role.DisplayName, role.Description, raw)
}

func (a *PostgresRBACAdapter) UpdateRole(ctx context.Context, tenantID string, role rbacContracts.RoleRecord) error {
	raw, err := json.Marshal(role.Permissions)
	if err != nil {
		return err
	}
	return a.writeRole(ctx, "postgres.rbac.update_role", tenantID, rbacQueries.FlowUpdateRole,
		role.Name, tenantID, role.DisplayName, role.Description, raw, role.Version)
}

func (a *PostgresRBACAdapter) DeleteRole(ctx context.Context, tenantID string, name rbacContracts.RoleName, version int64) error {
	return a.writeRole(ctx, "postgres.rbac.delete_role", tenantID, rbacQueries.FlowDeleteRole, name, tenantID, version)
}

func (a *PostgresRBACAdapter) writeRole(ctx context.Context, span, tenantID, query string, args ...any) error {
	return instrument.ClientSpan(ctx, span, func(ctx context.Context) error {
		var affected int64
		err := a.withFeatureTx(ctx, tenantID, func(tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, query, args...)
			if err != nil {
				return err
			}
			affected, err = res.RowsAffected()
			return err
		})
		var pqErr *pq.Error
		if stdErrors.As(err, &pqErr) {
			switch string(pqErr.Code) {
			case pqUniqueViolation:
				return errors.NewConflictError("a role with this name already exists")
			case pqForeignKeyViolation:
				return errors.NewConflictError("the role still has people; remove them first")
			case pqStringTooLong:
				return errors.NewValidationError("the role name or description is too long").At("name", "description")
			}
		}
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to write role: %w", err))
		}
		if affected == 0 {
			return errors.NewPreconditionFailedError("the role changed since it was read")
		}
		return nil
	}, attribute.String("tenant_id", tenantID))
}

func (a *PostgresRBACAdapter) BoundCustomPermissions(ctx context.Context, tenantID string, subjectID string) ([]rbacContracts.Permission, error) {
	return instrument.ClientSpanResult(ctx, "postgres.rbac.bound_custom_permissions", func(ctx context.Context) ([]rbacContracts.Permission, error) {
		var perms []rbacContracts.Permission
		err := a.withFeatureTx(ctx, tenantID, func(tx *sql.Tx) error {
			rows, err := tx.QueryContext(ctx, rbacQueries.FlowBoundCustomPermissions, tenantID, subjectID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				_, rolePerms, err := scanRolePermissionRow(rows)
				if err != nil {
					return err
				}
				perms = append(perms, rolePerms...)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("failed to query custom role permissions: %w", err))
		}
		return perms, nil
	}, attribute.String("tenant_id", tenantID), attribute.String("subject_id", subjectID))
}
