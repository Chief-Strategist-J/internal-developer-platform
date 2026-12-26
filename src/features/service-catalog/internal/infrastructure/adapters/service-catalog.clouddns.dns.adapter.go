package adapters

import (
	"context"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/dns"
	"internal-developer-platform/src/infra/observability/instrument"
)

var _ ports.DNSProviderPort = (*CloudDNSAdapter)(nil)

type CloudDNSAdapter struct {
	federation
	client *dns.CloudDNS
}

func NewCloudDNSAdapter(settings dns.Settings, credentials ports.CloudCredentialPort) *CloudDNSAdapter {
	return &CloudDNSAdapter{federation: federation{credentials}, client: dns.NewCloudDNS(settings)}
}

func (a *CloudDNSAdapter) UpsertRecord(ctx context.Context, zone ports.DNSZone, rec contracts.DNSRecord) error {
	return instrument.ClientSpan(ctx, "clouddns.upsert_record", func(ctx context.Context) error {
		cred, err := a.credential(ctx, zone)
		if err != nil {
			return err
		}
		existing, err := a.client.List(ctx, cred, zone.ZoneRef, rec.Name)
		if err != nil {
			return mapDNSError(err)
		}
		for _, found := range existing {
			if found.Type == rec.Type {
				return mapDNSError(a.client.Patch(ctx, cred, zone.ZoneRef, toClientRecord(rec)))
			}
		}
		return mapDNSError(a.client.Create(ctx, cred, zone.ZoneRef, toClientRecord(rec)))
	})
}

func (a *CloudDNSAdapter) DeleteRecord(ctx context.Context, zone ports.DNSZone, rec contracts.DNSRecord) error {
	return instrument.ClientSpan(ctx, "clouddns.delete_record", func(ctx context.Context) error {
		cred, err := a.credential(ctx, zone)
		if err != nil {
			return err
		}
		return mapDNSError(a.client.Delete(ctx, cred, zone.ZoneRef, toClientRecord(rec)))
	})
}

func (a *CloudDNSAdapter) ListRecords(ctx context.Context, zone ports.DNSZone, name string) ([]contracts.DNSRecord, error) {
	return instrument.ClientSpanResult(ctx, "clouddns.list_records", func(ctx context.Context) ([]contracts.DNSRecord, error) {
		cred, err := a.credential(ctx, zone)
		if err != nil {
			return nil, err
		}
		records, err := a.client.List(ctx, cred, zone.ZoneRef, name)
		return fromClientRecords(records), mapDNSError(err)
	})
}
