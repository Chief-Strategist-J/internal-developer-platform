/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing POSTGRES PLATFORM SETTINGS

  - Platform-wide rows without tenant; every change commits with an audit event of the acting tenant.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

const (
	platformAggregate = "platform-settings"
	eventPlatformSet  = "routing.platform-settings.updated.v1"
	eventHostAdded    = "routing.gitops-host.added.v1"
	eventHostRemoved  = "routing.gitops-host.removed.v1"
)

func (a *PostgresRoutingRepositoryAdapter) Platform(ctx context.Context) (contracts.PlatformSettings, error) {
	out := contracts.PlatformSettings{}
	err := a.within(ctx, uuid.Nil.String(), func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, queries.SelectPlatform)
		err := row.Scan(&out.ApplyLeaseSeconds, &out.EgressGatewaySelector, &out.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return out, err
}

func (a *PostgresRoutingRepositoryAdapter) SavePlatform(ctx context.Context, scope contracts.Scope, s contracts.PlatformSettings) error {
	return a.audited(ctx, scope, audit{event: eventPlatformSet, data: s}, func(tx *sql.Tx) error {
		return changed(tx.ExecContext(ctx, queries.UpsertPlatform, s.ApplyLeaseSeconds, s.EgressGatewaySelector, scope.ActorID, s.Version))
	})
}

func (a *PostgresRoutingRepositoryAdapter) Hosts(ctx context.Context) ([]contracts.GitHost, error) {
	out := []contracts.GitHost{}
	err := a.within(ctx, uuid.Nil.String(), func(tx *sql.Tx) error {
		return each(ctx, tx, queries.SelectGitHosts, func(rows *sql.Rows) error {
			host := contracts.GitHost{}
			err := rows.Scan(&host.Host, &host.CreatedBy, &host.CreatedAt)
			out = append(out, host)
			return err
		})
	})
	return out, err
}

func (a *PostgresRoutingRepositoryAdapter) AddHost(ctx context.Context, scope contracts.Scope, host string) error {
	return a.audited(ctx, scope, audit{event: eventHostAdded, data: contracts.GitHostRequest{Host: host}}, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, queries.InsertGitHost, host, scope.ActorID)
		return err
	})
}

func (a *PostgresRoutingRepositoryAdapter) RemoveHost(ctx context.Context, scope contracts.Scope, host string) error {
	return a.audited(ctx, scope, audit{event: eventHostRemoved, data: contracts.GitHostRequest{Host: host}}, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, queries.DeleteGitHost, host)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return errors.Join(err, sharedErrors.NewNotFoundError("host is not on the allowed list"))
		}
		return nil
	})
}

type audit struct {
	event string
	data  any
}

func (a *PostgresRoutingRepositoryAdapter) audited(ctx context.Context, scope contracts.Scope, entry audit, write func(*sql.Tx) error) error {
	tenant := utils.TenantUUID(scope.TenantID)
	return a.within(ctx, tenant, func(tx *sql.Tx) error {
		if err := write(tx); err != nil {
			return err
		}
		id, err := newRowID()
		if err != nil {
			return err
		}
		payload, err := json.Marshal(map[string]any{"actor": scope.ActorID, "change": entry.data})
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, queries.InsertOutbox, tenant, id, platformAggregate, entry.event, payload)
		return err
	})
}
