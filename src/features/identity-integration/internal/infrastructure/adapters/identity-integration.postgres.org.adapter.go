/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES ORGANISATION STORE (V.3 role 11)

 1. Role:
    - Persists the admin connection, invites and directory profiles.
 2. Invariants:
    - Tenant scoped; versioned writes; zero inline SQL; zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	stderrors "errors"
	"strings"

	"internal-developer-platform/src/features/identity-integration/internal/contracts"
	"internal-developer-platform/src/features/identity-integration/internal/infrastructure/queries"
)

type rowQuery struct {
	tenantID string
	name     string
	text     string
	args     []any
}

func listRows[T any](ctx context.Context, a *PostgresRepositoryAdapter, q rowQuery, scan func(*sql.Rows) (T, error)) ([]T, error) {
	out := []T{}
	err := a.withTenantTx(ctx, q.tenantID, q.name, func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, q.text, q.args...)
		if err != nil {
			return mapPGError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			item, err := scan(rows)
			if err != nil {
				return mapPGError(err)
			}
			out = append(out, item)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) versionedWrite(ctx context.Context, tenantID, name, query string, args ...any) (int64, bool, error) {
	var version int64
	err := a.withTenantTx(ctx, tenantID, name, func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, query, args...).Scan(&version)
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return mapPGError(err)
	})
	return version, version > 0, err
}

func (a *PostgresRepositoryAdapter) GetAdminConnection(ctx context.Context, tenantID string) (*contracts.AdminConnection, error) {
	var out *contracts.AdminConnection
	err := a.withTenantTx(ctx, tenantID, "db.select identity_idp_admin", func(ctx context.Context, tx *sql.Tx) error {
		c := contracts.AdminConnection{Configured: true}
		err := tx.QueryRowContext(ctx, queries.SelectAdminConnection, tenantID).
			Scan(&c.BaseURL, &c.Realm, &c.ClientID, &c.SecretRef, &c.InviteLifetimeHours, &c.Version)
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err == nil {
			out = &c
		}
		return mapPGError(err)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveAdminConnection(ctx context.Context, tenantID, actor string, c contracts.AdminConnection) (int64, bool, error) {
	query, last := queries.UpdateAdminConnection, any(c.Version)
	if c.Version == 0 {
		query, last = queries.InsertAdminConnection, actor
	}
	return a.versionedWrite(ctx, tenantID, "db.upsert identity_idp_admin", query,
		tenantID, c.BaseURL, c.Realm, c.ClientID, c.SecretRef, c.InviteLifetimeHours, last)
}

func scanInvite(rows *sql.Rows) (contracts.Invite, error) {
	var i contracts.Invite
	err := rows.Scan(&i.ID, &i.Email, &i.Role, &i.IDPUserID, &i.InvitedBy, &i.InvitedByName, &i.InvitedAt, &i.SentAt, &i.Version)
	return i, err
}

func (a *PostgresRepositoryAdapter) ListInvites(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.Invite, error) {
	return listRows(ctx, a, rowQuery{tenantID, "db.select identity_invites", queries.ListInvites, []any{tenantID, cursor, limit}}, scanInvite)
}

func (a *PostgresRepositoryAdapter) GetInvite(ctx context.Context, tenantID, id string) (*contracts.Invite, error) {
	found, err := listRows(ctx, a, rowQuery{tenantID, "db.select identity_invites", queries.SelectInvite, []any{tenantID, id}}, scanInvite)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	found[0].TenantID = tenantID
	return &found[0], nil
}

func (a *PostgresRepositoryAdapter) FindEmailUse(ctx context.Context, tenantID, email string) (member, invited bool, err error) {
	err = a.withTenantTx(ctx, tenantID, "db.select identity_email_use", func(ctx context.Context, tx *sql.Tx) error {
		return mapPGError(tx.QueryRowContext(ctx, queries.SelectEmailUse, tenantID, email).Scan(&member, &invited))
	})
	return member, invited, err
}

func (a *PostgresRepositoryAdapter) execCount(ctx context.Context, tenantID, name, query string, args ...any) (int64, error) {
	var n int64
	err := a.withTenantTx(ctx, tenantID, name, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return mapPGError(err)
		}
		n, err = res.RowsAffected()
		return mapPGError(err)
	})
	return n, err
}

func (a *PostgresRepositoryAdapter) InsertInvite(ctx context.Context, i contracts.Invite) error {
	_, err := a.execCount(ctx, i.TenantID, "db.upsert identity_invites", queries.UpsertInvite,
		i.TenantID, i.ID, i.Email, i.Role, i.IDPUserID, i.InvitedBy)
	return err
}

func (a *PostgresRepositoryAdapter) UpdateInvite(ctx context.Context, i contracts.Invite) (bool, error) {
	n, err := a.execCount(ctx, i.TenantID, "db.update identity_invites", queries.UpdateInvite,
		i.TenantID, i.ID, i.Role, i.SentAt, i.Version)
	return n > 0, err
}

func (a *PostgresRepositoryAdapter) DeleteInvite(ctx context.Context, tenantID, id string) error {
	_, err := a.execCount(ctx, tenantID, "db.delete identity_invites", queries.DeleteInvite, tenantID, id)
	return err
}

func scanOrgPerson(rows *sql.Rows) (contracts.OrgPerson, error) {
	var o contracts.OrgPerson
	var rolesCSV string
	var photoAt sql.NullTime
	p := &o.Profile
	err := rows.Scan(&o.ID, &o.Email, &o.DisplayName, &rolesCSV, &photoAt, &o.Self,
		&p.Title, &p.Team, &p.ManagerID, &p.Location, &p.Timezone, &p.JoinedOn, &p.Version)
	o.Roles = []string{}
	if rolesCSV != "" {
		o.Roles = strings.Split(rolesCSV, ",")
	}
	if photoAt.Valid {
		o.PhotoUpdatedAt = &photoAt.Time
	}
	return o, err
}

func (a *PostgresRepositoryAdapter) ListOrg(ctx context.Context, tenantID, principal, cursor string, limit int) ([]contracts.OrgPerson, error) {
	return listRows(ctx, a, rowQuery{tenantID, "db.select identity_org", queries.ListOrg, []any{tenantID, principal, cursor, limit}}, scanOrgPerson)
}

func (a *PostgresRepositoryAdapter) GetManagerID(ctx context.Context, tenantID, userID string) (string, error) {
	var id string
	err := a.withTenantTx(ctx, tenantID, "db.select identity_member_profiles", func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.SelectManagerID, tenantID, userID).Scan(&id)
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return mapPGError(err)
	})
	return id, err
}

func (a *PostgresRepositoryAdapter) SaveProfile(ctx context.Context, tenantID, actor, userID string, p contracts.MemberProfile) (int64, bool, error) {
	query, last := queries.UpdateProfile, any(p.Version)
	if p.Version == 0 {
		query, last = queries.InsertProfile, actor
	}
	return a.versionedWrite(ctx, tenantID, "db.upsert identity_member_profiles", query,
		tenantID, userID, p.Title, p.Team, p.ManagerID, p.Location, p.Timezone, p.JoinedOn, last)
}
