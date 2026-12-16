/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL POSTGRES CONNECTIONS & REPOSITORIES (V.3 role 11)

 1. Role:
    - ConnectionStore and RepositoryStore backed by PostgreSQL schema source_control_integration.
 2. Invariants:
    - Optimistic version checks return ErrVersionConflict when zero rows match. Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/infrastructure/queries"
)

func scanConnection(rows *sql.Rows) (contracts.Connection, error) {
	var c contracts.Connection
	var refsRaw, scopesRaw string
	if err := rows.Scan(&c.ID, &c.PublicID, &c.TenantID, &c.Provider, &c.Name, &c.BaseURL, &c.AuthScheme, &refsRaw,
		&c.CABundleRef, &scopesRaw, &c.State, &c.StateReason, &c.Origin, &c.Version, &c.VerifiedAt, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return c, err
	}
	return c, errors.Join(json.Unmarshal([]byte(refsRaw), &c.CredentialRefs), json.Unmarshal([]byte(scopesRaw), &c.Scopes))
}

func scanRepository(rows *sql.Rows) (contracts.Repository, error) {
	var r contracts.Repository
	var purpRaw, protRaw string
	if err := rows.Scan(&r.ID, &r.PublicID, &r.TenantID, &r.ConnectionID, &r.Owner, &r.Name, &r.DefaultBranch, &r.ServiceRef,
		&purpRaw, &r.BranchPolicy, &protRaw, &r.State, &r.StateReason, &r.WebhookID, &r.WebhookSecretRef, &r.PrevSecretRef,
		&r.SecretRotatedAt, &r.SecretGeneration, &r.Version, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return r, err
	}
	return r, errors.Join(json.Unmarshal([]byte(purpRaw), &r.Purposes), json.Unmarshal([]byte(protRaw), &r.ProtectedBranches))
}

func (a *PostgresAdapter) InsertConnection(ctx context.Context, c contracts.Connection) error {
	refsRaw, rErr := pgMarshalMap(c.CredentialRefs)
	scopesRaw, sErr := pgMarshalStrings(c.Scopes)
	if err := errors.Join(rErr, sErr); err != nil {
		return err
	}
	if _, err := pgExec(ctx, "db.insert tenant_ref", queries.FlowEnsureTenantRef, c.TenantID); err != nil {
		return err
	}
	_, err := pgExec(ctx, "db.insert connections", queries.FlowInsertConnection,
		c.ID, c.PublicID, c.TenantID, c.Provider, c.Name, c.BaseURL, c.AuthScheme, refsRaw,
		c.CABundleRef, scopesRaw, c.State, c.StateReason, c.Origin, c.Version, c.VerifiedAt, c.CreatedAt, c.UpdatedAt)
	return err
}

func (a *PostgresAdapter) GetConnection(ctx context.Context, tenantID, publicID string) (contracts.Connection, error) {
	return pgFirst(pgQueryRows(ctx, "db.select connections", queries.FlowGetConnection, scanConnection, tenantID, publicID))
}

func (a *PostgresAdapter) LockConnection(ctx context.Context, tenantID, publicID string) (contracts.Connection, error) {
	return pgFirst(pgQueryRows(ctx, "db.lock connections", queries.FlowLockConnection, scanConnection, tenantID, publicID))
}

func (a *PostgresAdapter) UpdateConnection(ctx context.Context, c contracts.Connection) error {
	refsRaw, rErr := pgMarshalMap(c.CredentialRefs)
	scopesRaw, sErr := pgMarshalStrings(c.Scopes)
	if err := errors.Join(rErr, sErr); err != nil {
		return err
	}
	n, err := pgExec(ctx, "db.update connections", queries.FlowUpdateConnection,
		c.TenantID, c.PublicID, c.Name, refsRaw, scopesRaw, c.State, c.StateReason, c.Version, c.VerifiedAt, c.UpdatedAt)
	if err == nil && n == 0 {
		return contracts.ErrVersionConflict
	}
	return err
}

func (a *PostgresAdapter) ListConnections(ctx context.Context, q contracts.ListQuery) ([]contracts.Connection, error) {
	return pgQueryRows(ctx, "db.select connections", queries.FlowListConnections, scanConnection, q.TenantID, q.AfterID, q.StateFilter, pgLimit(q.Limit))
}

func (a *PostgresAdapter) CountConnections(ctx context.Context, tenantID string) (int, error) {
	return pgCount(ctx, "db.count connections", queries.FlowCountConnections, tenantID)
}

func (a *PostgresAdapter) ResolveConnectionTenant(ctx context.Context, publicID string) (string, error) {
	rows, err := pgQueryRows(ctx, "db.select connections", queries.FlowResolveConnectionTenant, func(r *sql.Rows) (string, error) {
		var t string
		return t, r.Scan(&t)
	}, publicID)
	return pgFirst(rows, err)
}

func (a *PostgresAdapter) InsertRepository(ctx context.Context, r contracts.Repository) error {
	purpRaw, pErr := pgMarshalStrings(r.Purposes)
	protRaw, bErr := pgMarshalStrings(r.ProtectedBranches)
	if err := errors.Join(pErr, bErr); err != nil {
		return err
	}
	n, err := pgExec(ctx, "db.insert repositories", queries.FlowInsertRepository,
		r.ID, r.PublicID, r.TenantID, r.ConnectionID, r.Owner, r.Name, r.DefaultBranch, r.ServiceRef, purpRaw,
		r.BranchPolicy, protRaw, r.State, r.StateReason, r.WebhookID, r.WebhookSecretRef, r.PrevSecretRef,
		r.SecretRotatedAt, r.SecretGeneration, r.Version, r.CreatedAt, r.UpdatedAt)
	if err == nil && n == 0 {
		return contracts.ErrNotFound
	}
	return err
}

func (a *PostgresAdapter) GetRepository(ctx context.Context, tenantID, publicID string) (contracts.Repository, error) {
	return pgFirst(pgQueryRows(ctx, "db.select repositories", queries.FlowGetRepository, scanRepository, tenantID, publicID))
}

func (a *PostgresAdapter) LockRepository(ctx context.Context, tenantID, publicID string) (contracts.Repository, error) {
	return pgFirst(pgQueryRows(ctx, "db.lock repositories", queries.FlowLockRepository, scanRepository, tenantID, publicID))
}

func (a *PostgresAdapter) UpdateRepository(ctx context.Context, r contracts.Repository) error {
	n, err := pgExec(ctx, "db.update repositories", queries.FlowUpdateRepository,
		r.TenantID, r.PublicID, r.DefaultBranch, r.State, r.StateReason, r.WebhookSecretRef, r.PrevSecretRef,
		r.SecretRotatedAt, r.SecretGeneration, r.Version, r.UpdatedAt)
	if err == nil && n == 0 {
		return contracts.ErrVersionConflict
	}
	return err
}

func (a *PostgresAdapter) ListRepositories(ctx context.Context, q contracts.ListQuery) ([]contracts.Repository, error) {
	return pgQueryRows(ctx, "db.select repositories", queries.FlowListRepositories, scanRepository, q.TenantID, q.AfterID, q.ParentID, q.ServiceRef, q.StateFilter, pgLimit(q.Limit))
}

func (a *PostgresAdapter) CountRepositories(ctx context.Context, tenantID, connectionID string) (int, error) {
	return pgCount(ctx, "db.count repositories", queries.FlowCountRepositories, tenantID, connectionID)
}

func (a *PostgresAdapter) FindRepository(ctx context.Context, tenantID, connectionID, fullName string) (contracts.Repository, error) {
	return pgFirst(pgQueryRows(ctx, "db.select repositories", queries.FlowFindRepository, scanRepository, tenantID, connectionID, fullName))
}
