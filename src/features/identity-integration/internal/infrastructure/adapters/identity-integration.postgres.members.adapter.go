/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES MEMBER LOOKUP (V.3 role 11)

 1. Role:
    - Returns the active users of a tenant among the given subjects.
 2. Invariants:
    - Tenant scoped; zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"

	"github.com/lib/pq"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/queries"
)

func (a *PostgresRepositoryAdapter) ListActiveUsersBySubject(ctx context.Context, tenantID string, subjects []string) ([]contracts.IdentityUser, error) {
	var out []contracts.IdentityUser
	err := a.withTenantTx(ctx, tenantID, "db.select identity_users", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListActiveUsersBySubject, tenantID, pq.Array(subjects))
		if err != nil {
			return mapPGError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var u contracts.IdentityUser
			var groupsCSV, rolesCSV string
			if err := rows.Scan(&u.TenantID, &u.ID, &u.PublicID, &u.Issuer, &u.Subject, &u.Email, &u.DisplayName, &u.Status, &groupsCSV, &rolesCSV, &u.ApprovedBy, &u.IdempotencyKey, &u.Version); err != nil {
				return mapPGError(err)
			}
			out = append(out, u)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}
