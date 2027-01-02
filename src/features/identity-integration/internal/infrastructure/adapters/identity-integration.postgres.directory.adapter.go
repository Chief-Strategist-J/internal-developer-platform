/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRES MEMBER DIRECTORY (V.3 role 11)

 1. Role:
    - Persists tenant member settings and profile photos and reads the member directory.
 2. Invariants:
    - Tenant scoped; zero inline SQL; zero inline comments below this header.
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

func scanMember(rows *sql.Rows) (contracts.Member, error) {
	var m contracts.Member
	var rolesCSV string
	var lastActive, photoAt sql.NullTime
	err := rows.Scan(&m.ID, &m.Subject, &m.Email, &m.DisplayName, &m.Status, &rolesCSV, &m.Version, &lastActive, &photoAt, &m.Self)
	m.Roles = []string{}
	if rolesCSV != "" {
		m.Roles = strings.Split(rolesCSV, ",")
	}
	if lastActive.Valid {
		m.LastActiveAt = &lastActive.Time
	}
	if photoAt.Valid {
		m.PhotoUpdatedAt = &photoAt.Time
	}
	return m, err
}

func (a *PostgresRepositoryAdapter) ListMembers(ctx context.Context, f contracts.MemberFilter) ([]contracts.Member, error) {
	out := []contracts.Member{}
	err := a.withTenantTx(ctx, f.TenantID, "db.select identity_members", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListMembers, f.TenantID, f.Principal, f.Cursor, f.Status, f.Role, f.Search, f.Limit)
		if err != nil {
			return mapPGError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			m, err := scanMember(rows)
			if err != nil {
				return mapPGError(err)
			}
			out = append(out, m)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}

func queryCounts(ctx context.Context, tx *sql.Tx, query, tenantID string) ([]contracts.RoleCount, error) {
	out := []contracts.RoleCount{}
	rows, err := tx.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c contracts.RoleCount
		if err := rows.Scan(&c.Role, &c.Count); err != nil {
			return nil, mapPGError(err)
		}
		out = append(out, c)
	}
	return out, mapPGError(rows.Err())
}

func addStatusCounts(s *contracts.MemberSummary, counts []contracts.RoleCount) {
	for _, c := range counts {
		s.Total += c.Count
		switch contracts.UserStatus(c.Role) {
		case contracts.UserStatusActive:
			s.Active = c.Count
		case contracts.UserStatusPendingApproval:
			s.Pending = c.Count
		case contracts.UserStatusSuspended:
			s.Suspended = c.Count
		}
	}
}

func (a *PostgresRepositoryAdapter) SummarizeMembers(ctx context.Context, tenantID string) (contracts.MemberSummary, error) {
	var out contracts.MemberSummary
	err := a.withTenantTx(ctx, tenantID, "db.select identity_member_counts", func(ctx context.Context, tx *sql.Tx) error {
		statuses, err := queryCounts(ctx, tx, queries.CountMembersByStatus, tenantID)
		if err != nil {
			return err
		}
		addStatusCounts(&out, statuses)
		if out.Roles, err = queryCounts(ctx, tx, queries.CountMembersByRole, tenantID); err != nil {
			return err
		}
		if err = tx.QueryRowContext(ctx, queries.CountInvites, tenantID).Scan(&out.Invited); err != nil {
			return mapPGError(err)
		}
		out.Settings, err = selectMemberSettings(ctx, tx, tenantID)
		return err
	})
	return out, err
}

func selectMemberSettings(ctx context.Context, tx *sql.Tx, tenantID string) (contracts.MemberSettings, error) {
	var out contracts.MemberSettings
	err := tx.QueryRowContext(ctx, queries.SelectMemberSettings, tenantID).Scan(&out.SeatLimit, &out.MaxPhotoBytes, &out.Version)
	if stderrors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	return out, mapPGError(err)
}

func (a *PostgresRepositoryAdapter) GetMemberSettings(ctx context.Context, tenantID string) (contracts.MemberSettings, error) {
	var out contracts.MemberSettings
	err := a.withTenantTx(ctx, tenantID, "db.select identity_member_settings", func(ctx context.Context, tx *sql.Tx) (err error) {
		out, err = selectMemberSettings(ctx, tx, tenantID)
		return err
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) SaveMemberSettings(ctx context.Context, tenantID, actor string, in contracts.MemberSettings) (int64, bool, error) {
	var version int64
	err := a.withTenantTx(ctx, tenantID, "db.upsert identity_member_settings", func(ctx context.Context, tx *sql.Tx) error {
		query, last := queries.UpdateMemberSettings, any(in.Version)
		if in.Version == 0 {
			query, last = queries.InsertMemberSettings, actor
		}
		err := tx.QueryRowContext(ctx, query, tenantID, in.SeatLimit, in.MaxPhotoBytes, last).Scan(&version)
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return mapPGError(err)
	})
	return version, version > 0, err
}

func (a *PostgresRepositoryAdapter) FindMemberID(ctx context.Context, tenantID, principal string) (string, error) {
	var id string
	err := a.withTenantTx(ctx, tenantID, "db.select identity_member", func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.SelectMemberID, tenantID, principal).Scan(&id)
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return mapPGError(err)
	})
	return id, err
}

func (a *PostgresRepositoryAdapter) SaveMemberPhoto(ctx context.Context, tenantID, userID string, photo contracts.MemberPhoto) error {
	return a.withTenantTx(ctx, tenantID, "db.upsert identity_member_photos", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.UpsertMemberPhoto, tenantID, userID, photo.ContentType, photo.Data)
		return mapPGError(err)
	})
}

func (a *PostgresRepositoryAdapter) GetMemberPhoto(ctx context.Context, tenantID, userID string) (*contracts.MemberPhoto, error) {
	var out *contracts.MemberPhoto
	err := a.withTenantTx(ctx, tenantID, "db.select identity_member_photos", func(ctx context.Context, tx *sql.Tx) error {
		var p contracts.MemberPhoto
		err := tx.QueryRowContext(ctx, queries.SelectMemberPhoto, tenantID, userID).Scan(&p.ContentType, &p.Data)
		if stderrors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err == nil {
			out = &p
		}
		return mapPGError(err)
	})
	return out, err
}

func (a *PostgresRepositoryAdapter) DeleteMemberPhoto(ctx context.Context, tenantID, userID string) error {
	return a.withTenantTx(ctx, tenantID, "db.delete identity_member_photos", func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.DeleteMemberPhoto, tenantID, userID)
		return mapPGError(err)
	})
}

func (a *PostgresRepositoryAdapter) ListDirectory(ctx context.Context, tenantID, cursor string, limit int) ([]contracts.DirectoryEntry, error) {
	var out []contracts.DirectoryEntry
	err := a.withTenantTx(ctx, tenantID, "db.select identity_users", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.ListDirectory, tenantID, cursor, limit)
		if err != nil {
			return mapPGError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var e contracts.DirectoryEntry
			if err := rows.Scan(&e.UserID, &e.Subject, &e.DisplayName, &e.Active, &e.HasPhoto); err != nil {
				return mapPGError(err)
			}
			out = append(out, e)
		}
		return mapPGError(rows.Err())
	})
	return out, err
}
