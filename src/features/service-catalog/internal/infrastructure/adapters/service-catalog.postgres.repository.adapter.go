// Package adapters provides outbound repository adapters for Service Catalog.
//
// Architectural Blueprint:
// - Step 11 Adapter: PostgreSQL persistence adapter for Service Catalog.
// - Traced under client spans with error recording.
// - 100% comment-free function bodies.
package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"internal-developer-platform/src/infra/effect"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogQueries "internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	catalogDBSchema = "service_catalog"
	catalogDBRole   = "svc_service_catalog"
)

type PostgresServiceCatalogAdapter struct {
	db *sql.DB
}

func NewPostgresServiceCatalogAdapter(db *sql.DB) *PostgresServiceCatalogAdapter {
	return &PostgresServiceCatalogAdapter{db: db}
}

func (a *PostgresServiceCatalogAdapter) GetServiceByID(ctx context.Context, tenantID string, id string) (*catalogContracts.ServiceDescriptor, error) {
	return instrument.ClientSpanResult(ctx, "db.select service_descriptors", func(ctx context.Context) (*catalogContracts.ServiceDescriptor, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: catalogDBSchema, Role: catalogDBRole, TenantID: tenantID})
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("database transaction error: %w", err))
		}
		defer func() { _ = tx.Rollback() }()
		var svc catalogContracts.ServiceDescriptor
		var createdAt, updatedAt time.Time
		err = tx.QueryRowContext(ctx, catalogQueries.FlowSelectServiceDescriptorByID, tenantID, id).Scan(
			&svc.ID, &svc.TenantID, &svc.Name, &svc.Owner, &svc.Lifecycle, &svc.Status, &svc.Version, &createdAt, &updatedAt,
		)
		if err != nil {
			if err == sql.ErrNoRows {
				return nil, instrument.FromExternal(errors.NewNotFoundError("service not found in catalog"))
			}
			return nil, instrument.FromExternal(fmt.Errorf("database query error: %w", err))
		}
		svc.CreatedAt, svc.UpdatedAt = createdAt.UTC().Format(time.RFC3339), updatedAt.UTC().Format(time.RFC3339)
		return &svc, instrument.FromExternal(effect.Commit(ctx, tx))
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant_id", tenantID), attribute.String("service_id", id))
}

func (a *PostgresServiceCatalogAdapter) ListServices(ctx context.Context, tenantID string) ([]catalogContracts.ServiceDescriptor, error) {
	return a.ListServicesPage(ctx, tenantID, "", 100)
}

func (a *PostgresServiceCatalogAdapter) ListServicesPage(ctx context.Context, tenantID, cursor string, limit int) ([]catalogContracts.ServiceDescriptor, error) {
	if limit <= 0 {
		limit = 50
	}
	return instrument.ClientSpanResult(ctx, "db.select service_descriptors", func(ctx context.Context) ([]catalogContracts.ServiceDescriptor, error) {
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: catalogDBSchema, Role: catalogDBRole, TenantID: tenantID})
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("database transaction error: %w", err))
		}
		defer func() { _ = tx.Rollback() }()
		rows, err := tx.QueryContext(ctx, catalogQueries.FlowListServiceDescriptorsPage, tenantID, cursor, limit)
		if err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("database query error: %w", err))
		}
		defer func() { _ = rows.Close() }()
		out, scanErr := scanServiceCatalogRows(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		return out, instrument.FromExternal(effect.Commit(ctx, tx))
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant_id", tenantID))
}

func scanServiceCatalogRows(rows *sql.Rows) ([]catalogContracts.ServiceDescriptor, error) {
	out := []catalogContracts.ServiceDescriptor{}
	for rows.Next() {
		var svc catalogContracts.ServiceDescriptor
		var createdAt, updatedAt time.Time
		if err := rows.Scan(&svc.ID, &svc.TenantID, &svc.Name, &svc.Owner, &svc.Lifecycle, &svc.Status, &svc.Version, &createdAt, &updatedAt); err != nil {
			return nil, instrument.FromExternal(fmt.Errorf("database scan error: %w", err))
		}
		svc.CreatedAt, svc.UpdatedAt = createdAt.UTC().Format(time.RFC3339), updatedAt.UTC().Format(time.RFC3339)
		out = append(out, svc)
	}
	return out, instrument.FromExternal(rows.Err())
}

func (a *PostgresServiceCatalogAdapter) RegisterService(ctx context.Context, service *catalogContracts.ServiceDescriptor) error {
	return instrument.ClientSpan(ctx, "db.insert service_descriptors", func(ctx context.Context) error {
		now := time.Now().UTC()
		service.CreatedAt, service.UpdatedAt = now.Format(time.RFC3339), now.Format(time.RFC3339)
		if service.Version == 0 {
			service.Version = 1
		}
		tx, err := db.BeginFeatureTx(ctx, a.db, db.FeatureTxScope{Schema: catalogDBSchema, Role: catalogDBRole, TenantID: service.TenantID})
		if err != nil {
			return instrument.FromExternal(fmt.Errorf("failed to begin service catalog tx: %w", err))
		}
		defer func() { _ = tx.Rollback() }()
		_, err = tx.ExecContext(ctx, catalogQueries.FlowInsertServiceDescriptor,
			service.ID, service.TenantID, service.Name, service.Owner, service.Lifecycle, service.Status, service.Version, now, now,
		)
		if err != nil {
			return instrument.FromExternal(mapServiceCatalogSQLError(err))
		}
		return instrument.FromExternal(effect.Commit(ctx, tx))
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant_id", service.TenantID), attribute.String("service_id", service.ID))
}

func mapServiceCatalogSQLError(err error) error {
	if err == nil {
		return nil
	}
	if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "23505" {
		return errors.NewConflictError("service already exists in catalog")
	}
	if strings.Contains(err.Error(), "duplicate key value") || strings.Contains(err.Error(), "unique constraint") {
		return errors.NewConflictError("service already exists in catalog")
	}
	return fmt.Errorf("failed to insert service descriptor into postgres: %w", err)
}
