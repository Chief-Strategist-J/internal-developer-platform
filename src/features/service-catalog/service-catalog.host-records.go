/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HOST RECORDS SURFACE (V.3 role 13, X-05)

 1. Public Surface:
    - Lets another feature, through a bridge, read and write a host record with the tenant's saved DNS settings.
 2. Invariants:
    - Fails closed when no settings are saved or the provider is disabled; callers enforce record ownership.
*/
package servicecatalog

import (
	"context"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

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

func (m *ServiceCatalogModule) hostZone(ctx context.Context, z HostZone) (ports.DNSProviderPort, ports.DNSZone, error) {
	if err := rules.ValidateDNSBinding(z.Provider, z.ZoneRef, z.CloudConnectionID); err != nil {
		return nil, ports.DNSZone{}, err
	}
	settings, err := m.domains.DNSSettings(ctx, z.TenantID)
	if sharedErrors.IsNotFoundError(err) {
		return nil, ports.DNSZone{}, sharedErrors.NewRuleViolationError("DNS_SETTINGS_MISSING", "a platform administrator must set the DNS settings first")
	}
	if err != nil {
		return nil, ports.DNSZone{}, err
	}
	provider := m.domains.Providers[z.Provider]
	if provider == nil {
		return nil, ports.DNSZone{}, sharedErrors.NewDownstreamUnavailableError("this DNS provider is not available")
	}
	return provider, ports.DNSZone{
		TenantID: z.TenantID, Provider: z.Provider, ZoneRef: z.ZoneRef, CloudConnectionID: z.CloudConnectionID,
		Region: settings.Route53SigningRegion, RequestsPerSecond: settings.RequestsPerSecond,
	}, nil
}

func (m *ServiceCatalogModule) HostRecords(ctx context.Context, z HostZone, name string) ([]HostRecord, error) {
	provider, zone, err := m.hostZone(ctx, z)
	if err != nil {
		return nil, err
	}
	records, err := provider.ListRecords(ctx, zone, name)
	out := make([]HostRecord, 0, len(records))
	for _, r := range records {
		out = append(out, HostRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
	}
	return out, err
}

func (m *ServiceCatalogModule) UpsertHostRecord(ctx context.Context, z HostZone, r HostRecord) error {
	provider, zone, err := m.hostZone(ctx, z)
	if err != nil {
		return err
	}
	return provider.UpsertRecord(ctx, zone, contracts.DNSRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
}

func (m *ServiceCatalogModule) DeleteHostRecord(ctx context.Context, z HostZone, r HostRecord) error {
	provider, zone, err := m.hostZone(ctx, z)
	if err != nil {
		return err
	}
	return provider.DeleteRecord(ctx, zone, contracts.DNSRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
}
