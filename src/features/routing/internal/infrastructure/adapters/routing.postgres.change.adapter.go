/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Routing POSTGRES CHANGES, POLICY AND SETTINGS

  - The runner transaction sets app.routing_runner so only in-flight rows are visible across tenants.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"internal-developer-platform/src/features/routing/internal/contracts"
	"internal-developer-platform/src/features/routing/internal/infrastructure/ports"
	"internal-developer-platform/src/features/routing/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/utils"
)

func scanChange(rows *sql.Rows) (contracts.NetworkChange, error) {
	c := contracts.NetworkChange{}
	err := rows.Scan(&c.ID, &c.ClusterID, &c.Environment, &c.ResourceKind, &c.ResourceID, &c.Operation, &c.State, &c.PlanHash,
		&c.ExpiresAt, &c.AuthorID, &c.ApproverID, &c.ApprovedAt, &c.GitCommit, &c.PullRequestURL, &c.FailureCode, &c.RollbackOf,
		&c.Version, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (a *PostgresRoutingRepositoryAdapter) changes(ctx context.Context, tenantID, query string, args ...any) ([]contracts.NetworkChange, error) {
	out := []contracts.NetworkChange{}
	err := a.within(ctx, tenantID, func(tx *sql.Tx) error {
		return each(ctx, tx, query, func(rows *sql.Rows) error {
			c, err := scanChange(rows)
			out = append(out, c)
			return err
		}, args...)
	})
	return out, err
}

func (a *PostgresRoutingRepositoryAdapter) GetChange(ctx context.Context, tenantID, changeID string) (contracts.NetworkChange, error) {
	items, err := a.changes(ctx, tenantID, queries.SelectChange, changeID)
	if err == nil && len(items) == 0 {
		err = sharedErrors.NewNotFoundError("network change not found")
	}
	if err != nil {
		return contracts.NetworkChange{}, err
	}
	return items[0], nil
}

func (a *PostgresRoutingRepositoryAdapter) ListChanges(ctx context.Context, tenantID string, filter ports.ChangeFilter) ([]contracts.NetworkChange, error) {
	return a.changes(ctx, tenantID, queries.ListChanges, filter.State, filter.ClusterID, filter.ResourceID)
}

func (a *PostgresRoutingRepositoryAdapter) GetChangeDiff(ctx context.Context, tenantID, changeID string) (contracts.NetworkChangeDiff, error) {
	d := contracts.NetworkChangeDiff{}
	err := a.within(ctx, tenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.SelectDiff, changeID).Scan(&d.ChangeID, &d.ManifestBefore, &d.ManifestAfter, &d.PlanHash)
		if errors.Is(err, sql.ErrNoRows) {
			return sharedErrors.NewNotFoundError("network change not found")
		}
		return err
	})
	return d, err
}

func finish(ctx context.Context, tx *sql.Tx, c contracts.NetworkChange) error {
	if c.State != contracts.ChangeStateSucceeded {
		return nil
	}
	if table := tables[c.ResourceKind]; table != "" {
		if err := execAll(ctx, tx, c.ResourceID, sprintTable(queries.FinishDelete, table)); err != nil {
			return err
		}
	}
	if c.RollbackOf == "" {
		return nil
	}
	return execAll(ctx, tx, c.RollbackOf, queries.RollBack)
}

func (a *PostgresRoutingRepositoryAdapter) SaveChange(ctx context.Context, tenantID string, change contracts.NetworkChange) error {
	tenant := utils.TenantUUID(tenantID)
	return a.within(ctx, tenant, func(tx *sql.Tx) error {
		if err := changed(updateChange(ctx, tx, change)); err != nil {
			return err
		}
		if err := finish(ctx, tx, change); err != nil {
			return err
		}
		return emit(ctx, tx, tenant, change)
	})
}

func (a *PostgresRoutingRepositoryAdapter) ClaimChanges(ctx context.Context, owner string, leaseSeconds int, handled []string) ([]ports.ClaimedChange, error) {
	out := []ports.ClaimedChange{}
	err := a.withinPlatform(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, queries.RunnerScope); err != nil {
			return err
		}
		return each(ctx, tx, queries.ClaimChanges, func(rows *sql.Rows) error {
			claim := ports.ClaimedChange{}
			err := rows.Scan(&claim.TenantID, &claim.ID)
			out = append(out, claim)
			return err
		}, owner, leaseSeconds, strings.Join(handled, ","))
	})
	return out, err
}

func (a *PostgresRoutingRepositoryAdapter) BeginStep(ctx context.Context, tenantID, changeID, step string) (ports.Step, error) {
	out := ports.Step{}
	id, err := newRowID()
	if err != nil {
		return out, err
	}
	tenant := utils.TenantUUID(tenantID)
	err = a.within(ctx, tenant, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, queries.BeginStep, tenant, id, changeID, step).Scan(&out.ElapsedSeconds)
	})
	return out, err
}

func (a *PostgresRoutingRepositoryAdapter) Settings(ctx context.Context, tenantID, clusterID string) (contracts.DeliverySettings, error) {
	s := contracts.DeliverySettings{ClusterID: clusterID}
	err := a.within(ctx, tenantID, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, queries.SelectSettings, clusterID).Scan(&s.ClusterID, &s.GitRepositoryURL, &s.GitRef,
			&s.ManifestPath, &s.ArgoApplicationName, &s.ChangeExpirySeconds, &s.SyncTimeoutSeconds, &s.VerifyTimeoutSecs,
			&s.MaxErrorRatio, &s.MaxP99LatencyMs, &s.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return s, err
}

func (a *PostgresRoutingRepositoryAdapter) SaveSettings(ctx context.Context, tenantID string, s contracts.DeliverySettings) error {
	tenant := utils.TenantUUID(tenantID)
	return a.within(ctx, tenant, func(tx *sql.Tx) error {
		return changed(tx.ExecContext(ctx, queries.UpsertSettings, tenant, s.ClusterID, s.GitRepositoryURL, s.GitRef, s.ManifestPath,
			s.ArgoApplicationName, s.ChangeExpirySeconds, s.SyncTimeoutSeconds, s.VerifyTimeoutSecs, s.MaxErrorRatio,
			s.MaxP99LatencyMs, s.Version))
	})
}
