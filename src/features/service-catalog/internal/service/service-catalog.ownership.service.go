package service

import (
	"context"

	"go.opentelemetry.io/otel/attribute"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type serviceOwnershipRepo interface {
	ListServicesByOwner(ctx context.Context, tenantID string, owners []string) ([]catalogContracts.ServiceDescriptor, error)
	ReassignServiceOwner(ctx context.Context, tenantID, serviceID string, from []string, to string) error
}

func (s *ServiceCatalogService) ownershipRepo(tenantID string) (serviceOwnershipRepo, error) {
	repo, ok := s.repo.(serviceOwnershipRepo)
	if !ok || tenantID == "" {
		return nil, instrument.FromExternal(errors.NewValidationError("service ownership is not available without a tenant"))
	}
	return repo, nil
}

func (s *ServiceCatalogService) ListServicesByOwner(ctx context.Context, tenantID string, owners []string) ([]catalogContracts.ServiceDescriptor, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"list_by_owner", func(ctx context.Context) ([]catalogContracts.ServiceDescriptor, error) {
		repo, err := s.ownershipRepo(tenantID)
		if err != nil {
			return nil, err
		}
		return repo.ListServicesByOwner(ctx, tenantID, owners)
	}, attribute.String("tenant_id", tenantID))
}

func (s *ServiceCatalogService) ReassignServiceOwner(ctx context.Context, tenantID, serviceID string, from []string, to string) error {
	return instrument.Span(ctx, catalogContracts.SpanServicePrefix+"reassign_owner", func(ctx context.Context) error {
		repo, err := s.ownershipRepo(tenantID)
		if err != nil {
			return err
		}
		if to == "" {
			return instrument.FromExternal(errors.NewValidationError("a new owner is required").At("owner"))
		}
		return repo.ReassignServiceOwner(ctx, tenantID, serviceID, from, to)
	})
}
