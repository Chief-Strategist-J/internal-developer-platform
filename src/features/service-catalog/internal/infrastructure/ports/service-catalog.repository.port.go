package ports

import (
	"context"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
)

type ServiceCatalogRepositoryPort interface {
	GetServiceByID(ctx context.Context, tenantID string, id string) (*catalogContracts.ServiceDescriptor, error)
	ListServices(ctx context.Context, tenantID string) ([]catalogContracts.ServiceDescriptor, error)
	RegisterService(ctx context.Context, service *catalogContracts.ServiceDescriptor) error
}
