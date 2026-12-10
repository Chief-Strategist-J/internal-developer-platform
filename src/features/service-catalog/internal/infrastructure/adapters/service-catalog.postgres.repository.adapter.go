// Package adapters provides outbound repository adapters for Service Catalog.
//
// Architectural Blueprint:
// - Step 11 Adapter: PostgreSQL persistence adapter for Service Catalog.
// - Traced under OpenTelemetry child spans with error recording.
// - 100% comment-free function bodies.
package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogQueries "internal-developer-platform/src/features/service-catalog/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

type PostgresServiceCatalogAdapter struct {
	db *sql.DB
}

func NewPostgresServiceCatalogAdapter(db *sql.DB) *PostgresServiceCatalogAdapter {
	return &PostgresServiceCatalogAdapter{db: db}
}

func (a *PostgresServiceCatalogAdapter) GetServiceByID(ctx context.Context, tenantID string, id string) (*catalogContracts.ServiceDescriptor, error) {
	return observability.RunTraced(ctx, "postgres.catalog.get_by_id", func(ctx context.Context) (*catalogContracts.ServiceDescriptor, error) {
		var svc catalogContracts.ServiceDescriptor
		var createdAt, updatedAt time.Time
		err := a.db.QueryRowContext(ctx, catalogQueries.FlowSelectServiceDescriptorByID, tenantID, id).Scan(
			&svc.ID, &svc.TenantID, &svc.Name, &svc.Owner, &svc.Lifecycle, &svc.Status, &svc.Version, &createdAt, &updatedAt,
		)
		if err != nil {
			if err == sql.ErrNoRows {
				return nil, errors.NewNotFoundError("service not found in catalog")
			}
			return nil, fmt.Errorf("database query error: %w", err)
		}
		svc.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		svc.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		return &svc, nil
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant_id", tenantID), attribute.String("service_id", id))
}

func (a *PostgresServiceCatalogAdapter) ListServices(ctx context.Context, tenantID string) ([]catalogContracts.ServiceDescriptor, error) {
	return observability.RunTraced(ctx, "postgres.catalog.list", func(ctx context.Context) ([]catalogContracts.ServiceDescriptor, error) {
		rows, err := a.db.QueryContext(ctx, catalogQueries.FlowSelectServiceDescriptorsByTenant, tenantID)
		if err != nil {
			return nil, fmt.Errorf("database query error: %w", err)
		}
		defer func() { _ = rows.Close() }()
		out := []catalogContracts.ServiceDescriptor{}
		for rows.Next() {
			var svc catalogContracts.ServiceDescriptor
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&svc.ID, &svc.TenantID, &svc.Name, &svc.Owner, &svc.Lifecycle, &svc.Status, &svc.Version, &createdAt, &updatedAt); err != nil {
				return nil, fmt.Errorf("database scan error: %w", err)
			}
			svc.CreatedAt = createdAt.UTC().Format(time.RFC3339)
			svc.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
			out = append(out, svc)
		}
		return out, rows.Err()
	}, attribute.String("db.system", "postgresql"), attribute.String("tenant_id", tenantID))
}

func (a *PostgresServiceCatalogAdapter) RegisterService(ctx context.Context, service *catalogContracts.ServiceDescriptor) error {
	return observability.WithSpan(ctx, "postgres.catalog.register", func(ctx context.Context) error {
		now := time.Now().UTC()
		service.CreatedAt, service.UpdatedAt = now.Format(time.RFC3339), now.Format(time.RFC3339)
		if service.Version == 0 {
			service.Version = 1
		}
		_, err := a.db.ExecContext(ctx, catalogQueries.FlowInsertServiceDescriptor,
			service.ID, service.TenantID, service.Name, service.Owner, service.Lifecycle, service.Status, service.Version, now, now,
		)
		return mapServiceCatalogSQLError(err)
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
