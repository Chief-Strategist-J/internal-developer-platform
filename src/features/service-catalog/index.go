/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG INDEX (V.3 role 13, X-05)

 1. Public Surface:
    - Exports ServiceCatalogModule, BuildModule, and CatalogBridgeProvider for X-03 cross-feature bridges.
    - Internal services, adapters, and ports remain unexposed outside this package.
*/
package servicecatalog

import (
	"context"

	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
)

type (
	CloudCredential         = ports.CloudCredential
	CloudCredentialBridge   = ports.CloudCredentialPort
	DomainKey               = ports.DomainKey
	GatewayAttachmentBridge = ports.GatewayAttachmentPort
)

type CatalogServiceSummary struct {
	ID     string
	Name   string
	Owner  string
	Status string
}

type CatalogBridgeProvider interface {
	GetServiceOwner(ctx context.Context, tenantID string, serviceID string) (CatalogServiceSummary, error)
	ListOwnedServices(ctx context.Context, tenantID string, owners []string) ([]CatalogServiceSummary, error)
	ReassignServiceOwner(ctx context.Context, tenantID, serviceID string, from []string, to string) error
}

type AppLookupBridge interface {
	ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error)
}

type SecretRefVerifierBridge interface {
	SecretExists(ctx context.Context, tenantID, secretRef string) (bool, error)
}

type HostZone struct {
	TenantID          string
	Provider          string
	ZoneRef           string
	CloudConnectionID string
}

type HostRecord struct {
	Name   string
	Type   string
	TTL    int
	Values []string
}

func NewModule(deps ModuleDeps) *ServiceCatalogModule {
	return BuildModule(deps)
}
