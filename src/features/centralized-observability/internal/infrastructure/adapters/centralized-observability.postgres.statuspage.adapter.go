/*
ALGORITHM & ARCHITECTURE BLUEPRINT: STATUS PAGE POSTGRES ADAPTER (V.3 role 11)

 1. Role:
    - Status pages and share links.
 2. Invariants:
    - Database text never leaves the adapter. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func scanPage(row interface{ Scan(...any) error }) (contracts.StatusPage, error) {
	var p contracts.StatusPage
	var components []byte
	if err := row.Scan(&p.ID, &p.Name, &components, &p.Version); err != nil {
		return p, err
	}
	return p, json.Unmarshal(components, &p.Components)
}

func (a *OperationsPostgresAdapter) Pages(ctx context.Context, tenantID, afterID string, limit int) ([]contracts.StatusPage, error) {
	out := []contracts.StatusPage{}
	err := a.tenant(ctx, tenantID, "pages", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.PageList, tenantID, afterID, limit)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			page, err := scanPage(rows)
			if err != nil {
				return err
			}
			out = append(out, page)
		}
		return rows.Err()
	})
	return out, err
}

func (a *OperationsPostgresAdapter) Page(ctx context.Context, tenantID, id string) (contracts.StatusPage, error) {
	var page contracts.StatusPage
	err := a.tenant(ctx, tenantID, "page", func(ctx context.Context, tx *sql.Tx) error {
		var err error
		page, err = scanPage(tx.QueryRowContext(ctx, queries.PageGet, tenantID, id))
		if errors.Is(err, sql.ErrNoRows) {
			return sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound)
		}
		return err
	})
	return page, err
}

func (a *OperationsPostgresAdapter) InsertPage(ctx context.Context, tenantID string, p contracts.StatusPage, limit int, e contracts.AuditEntry) error {
	components, err := json.Marshal(p.Components)
	if err != nil {
		return err
	}
	return a.tenant(ctx, tenantID, "insert_page", func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.ConnectionEnsureTenant, tenantID); err != nil {
			return err
		}
		if err := holdRoom(ctx, tx, roomCheck{tenantID, queries.PageCount, limit, contracts.MsgPageLimit}); err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, queries.PageInsert, tenantID, id.String(), p.ID, p.Name, string(components)); err != nil {
			return err
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func (a *OperationsPostgresAdapter) UpdatePage(ctx context.Context, tenantID string, p contracts.StatusPage, expected int64, e contracts.AuditEntry) error {
	components, err := json.Marshal(p.Components)
	if err != nil {
		return err
	}
	return a.tenant(ctx, tenantID, "update_page", func(ctx context.Context, tx *sql.Tx) error {
		err := changed(tx.ExecContext(ctx, queries.PageUpdate, tenantID, p.ID, p.Name, string(components), expected))
		if err != nil {
			return missingPage(ctx, tx, tenantID, p.ID, err)
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func (a *OperationsPostgresAdapter) DeletePage(ctx context.Context, tenantID, id string, expected int64, e contracts.AuditEntry) error {
	return a.tenant(ctx, tenantID, "delete_page", func(ctx context.Context, tx *sql.Tx) error {
		if err := changed(tx.ExecContext(ctx, queries.PageDelete, tenantID, id, expected)); err != nil {
			return missingPage(ctx, tx, tenantID, id, err)
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func (a *OperationsPostgresAdapter) Links(ctx context.Context, tenantID, pageID, afterID string, limit int) ([]contracts.ShareLink, error) {
	out := []contracts.ShareLink{}
	err := a.tenant(ctx, tenantID, "links", func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, queries.LinkList, tenantID, pageID, limit, afterID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var l contracts.ShareLink
			if err := rows.Scan(&l.ID, &l.PageID, &l.ExpiresAt, &l.RevokedAt, &l.CreatedAt); err != nil {
				return err
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	return out, err
}

func (a *OperationsPostgresAdapter) InsertLink(ctx context.Context, tenantID string, l contracts.ShareLink, tokenHash []byte, e contracts.AuditEntry) error {
	return a.tenant(ctx, tenantID, "insert_link", func(ctx context.Context, tx *sql.Tx) error {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, queries.LinkInsert, tenantID, id.String(), l.ID, l.PageID, tokenHash, l.ExpiresAt, l.CreatedAt); err != nil {
			return err
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func (a *OperationsPostgresAdapter) RevokeLink(ctx context.Context, tenantID, pageID, linkID string, e contracts.AuditEntry) error {
	return a.tenant(ctx, tenantID, "revoke_link", func(ctx context.Context, tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, queries.LinkRevoke, tenantID, pageID, linkID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound)
		}
		return recordAudit(ctx, tx, tenantID, e)
	})
}

func (a *OperationsPostgresAdapter) ResolveLink(ctx context.Context, tokenHash []byte) (tenantID, pageID string, err error) {
	err = a.run(ctx, "resolve_link", db.FeatureTxScope{Role: platformWorkerRole, Platform: true}, func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.LinkResolve, tokenHash).Scan(&tenantID, &pageID)
		if errors.Is(err, sql.ErrNoRows) {
			return sharedErrors.NewNotFoundError(contracts.MsgLinkInvalid)
		}
		return err
	})
	if err != nil {
		return "", "", err
	}
	err = a.tenant(ctx, tenantID, "resolve_link_page", func(ctx context.Context, tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.PagePublicID, tenantID, pageID).Scan(&pageID)
	})
	return tenantID, pageID, err
}

func missingPage(ctx context.Context, tx *sql.Tx, tenantID, id string, stale error) error {
	if _, err := scanPage(tx.QueryRowContext(ctx, queries.PageGet, tenantID, id)); errors.Is(err, sql.ErrNoRows) {
		return sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound)
	}
	return stale
}
