/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POSTGRESQL GCP CONNECTION ADAPTER (V.3 role 11)

 1. Role:
    - Implements GCPConnectionPort: one GCP connection per tenant, holding the secrets-management reference and never the credential.
 2. Invariants:
    - Every statement runs in a tenant transaction under FORCE RLS; a missing scope fails closed; SQL lives in queries constants.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"database/sql"
	"errors"
	"internal-developer-platform/src/infra/effect"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/self-service-provisioning/internal/contracts"
	"internal-developer-platform/src/features/self-service-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	registrySchema          = "self_service_provisioning"
	registryRole            = "svc_self_service_provisioning"
	pgInsufficientPrivilege = "42501"
	spanGCPConnectionSave   = "self_service.adapter.gcp_connection.save"
	spanGCPConnectionGet    = "self_service.adapter.gcp_connection.get"
)

type PostgresGCPConnectionAdapter struct {
	db *sql.DB
}

func NewPostgresGCPConnectionAdapter(conn *sql.DB) *PostgresGCPConnectionAdapter {
	return &PostgresGCPConnectionAdapter{db: conn}
}

func (a *PostgresGCPConnectionAdapter) begin(ctx context.Context, tenantID string) (*sql.Tx, error) {
	sc, err := db.ScopeFromContext(ctx)
	if err != nil || sc.TenantID == "" || sc.TenantID != tenantID {
		return nil, contracts.WithCause(sharedErrors.NewUnauthorizedError("tenant scope is required"), instrument.FromExternal(err))
	}
	tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: registrySchema, Role: registryRole, TenantID: tenantID})
	if err != nil {
		return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("gcp connection store is unavailable"), instrument.FromExternal(err))
	}
	return tx, nil
}

func (a *PostgresGCPConnectionAdapter) SaveConnection(ctx context.Context, conn contracts.GCPConnection) (*contracts.GCPConnection, error) {
	return instrument.ClientSpanResult(ctx, spanGCPConnectionSave, func(c context.Context) (*contracts.GCPConnection, error) {
		tx, err := a.begin(c, conn.TenantID)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		out := contracts.GCPConnection{TenantID: conn.TenantID}
		err = tx.QueryRowContext(c, queries.UpsertGCPConnectionSQL, conn.TenantID, conn.ProjectID, conn.APIBaseURL, conn.CredentialRef,
			conn.PollIntervalSeconds, conn.OperationTimeoutSeconds, conn.Version).Scan(&out.ProjectID, &out.APIBaseURL, &out.CredentialRef,
			&out.PollIntervalSeconds, &out.OperationTimeoutSeconds, &out.CreatedAt, &out.UpdatedAt, &out.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sharedErrors.NewPreconditionFailedError("If-Match does not match the current version")
		}
		if err != nil {
			return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("gcp connection could not be saved"), instrument.FromExternal(err))
		}
		if err = effect.Commit(c, tx); err != nil {
			return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("gcp connection could not be saved"), instrument.FromExternal(err))
		}
		return &out, nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}

func (a *PostgresGCPConnectionAdapter) GetConnection(ctx context.Context, tenantID string) (*contracts.GCPConnection, error) {
	return instrument.ClientSpanResult(ctx, spanGCPConnectionGet, func(c context.Context) (*contracts.GCPConnection, error) {
		tx, err := a.begin(c, tenantID)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		out := contracts.GCPConnection{TenantID: tenantID}
		err = tx.QueryRowContext(c, queries.SelectGCPConnectionSQL, tenantID).Scan(&out.ProjectID, &out.APIBaseURL, &out.CredentialRef,
			&out.PollIntervalSeconds, &out.OperationTimeoutSeconds, &out.CreatedAt, &out.UpdatedAt, &out.Version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, sharedErrors.NewNotFoundError("gcp connection not found")
		}
		if err != nil {
			return nil, contracts.WithCause(sharedErrors.NewDownstreamUnavailableError("gcp connection could not be read"), instrument.FromExternal(err))
		}
		return &out, nil
	}, attribute.String(attrDBSystem, dbSystemPostgres))
}
