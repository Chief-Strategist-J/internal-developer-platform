// Package service provides domain orchestration for Service Catalog.
//
// Architectural Blueprint:
// - Step 06 Service: Domain orchestrator for service registry and discovery.
// - Enforces child span propagation via the instrument package.
// - 100% comment-free function bodies.
package service

import (
	"context"

	"go.opentelemetry.io/otel/attribute"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	catalogPorts "internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type ServiceCatalogService struct {
	repo           catalogPorts.ServiceCatalogRepositoryPort
	clock          kernel.Clock
	domRepo        catalogPorts.AppDomainRepositoryPort
	dnsVerifier    catalogPorts.DNSVerifierPort
	tlsIssuer      catalogPorts.TLSCertIssuerPort
	appLookup      catalogPorts.AppLookupPort
	secretVerifier catalogPorts.SecretRefVerifierPort
	domParams      catalogContracts.DomainParams
}

func NewServiceCatalogService(repo catalogPorts.ServiceCatalogRepositoryPort) *ServiceCatalogService {
	return &ServiceCatalogService{
		repo:  repo,
		clock: catalogContracts.DefaultClock(),
	}
}

func (s *ServiceCatalogService) WithClock(clock kernel.Clock) *ServiceCatalogService {
	if clock != nil {
		s.clock = clock
	}
	return s
}

func (s *ServiceCatalogService) RegisterService(ctx context.Context, input catalogContracts.RegisterServiceInput) (*catalogContracts.ServiceDescriptor, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"register", func(ctx context.Context) (*catalogContracts.ServiceDescriptor, error) {
		if err := instrument.SpanWithDepth(ctx, catalogContracts.SpanSchemaPrefix+"register", instrument.D2, func(context.Context) error { return catalogContracts.ValidateRegisterServiceInput(input) }); err != nil {
			return nil, err
		}
		now := s.clock.Now().UTC().Format(catalogContracts.TimeLayout)
		lifecycle := input.Lifecycle
		if lifecycle == "" {
			lifecycle = "production"
		}
		descriptor := &catalogContracts.ServiceDescriptor{
			ID:        input.ID,
			TenantID:  input.TenantID,
			Name:      input.Name,
			Owner:     input.Owner,
			Lifecycle: lifecycle,
			Status:    catalogContracts.ServiceStatusActive,
			Version:   1,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.repo.RegisterService(ctx, descriptor); err != nil {
			return nil, err
		}
		return descriptor, nil
	}, attribute.String("tenant_id", input.TenantID), attribute.String("service_id", input.ID))
}

type pagedCatalogRepo interface {
	ListServicesPage(ctx context.Context, tenantID, cursor string, limit int) ([]catalogContracts.ServiceDescriptor, error)
}

func (s *ServiceCatalogService) ListServices(ctx context.Context, tenantID string) ([]catalogContracts.ServiceDescriptor, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"list", func(ctx context.Context) ([]catalogContracts.ServiceDescriptor, error) {
		if tenantID == "" {
			return nil, instrument.FromExternal(errors.NewValidationError("tenantId is required"))
		}
		return s.repo.ListServices(ctx, tenantID)
	}, attribute.String("tenant_id", tenantID))
}

func (s *ServiceCatalogService) ListServicesPage(ctx context.Context, tenantID, cursor string, limit int) ([]catalogContracts.ServiceDescriptor, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"list_page", func(ctx context.Context) ([]catalogContracts.ServiceDescriptor, error) {
		if tenantID == "" {
			return nil, instrument.FromExternal(errors.NewValidationError("tenantId is required"))
		}
		if p, ok := s.repo.(pagedCatalogRepo); ok {
			return p.ListServicesPage(ctx, tenantID, cursor, limit)
		}
		return s.repo.ListServices(ctx, tenantID)
	}, attribute.String("tenant_id", tenantID))
}

func (s *ServiceCatalogService) GetService(ctx context.Context, tenantID string, id string) (*catalogContracts.ServiceDescriptor, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"get", func(ctx context.Context) (*catalogContracts.ServiceDescriptor, error) {
		if tenantID == "" || id == "" {
			return nil, instrument.FromExternal(errors.NewValidationError("tenantId and id are required"))
		}
		return s.repo.GetServiceByID(ctx, tenantID, id)
	}, attribute.String("tenant_id", tenantID), attribute.String("service_id", id))
}
