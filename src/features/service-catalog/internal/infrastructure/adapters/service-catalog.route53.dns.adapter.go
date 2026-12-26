package adapters

import (
	"context"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/dns"
	"internal-developer-platform/src/infra/observability/instrument"
)

var _ ports.DNSProviderPort = (*Route53DNSAdapter)(nil)

type Route53DNSAdapter struct {
	federation
	client *dns.Route53
}

func NewRoute53DNSAdapter(settings dns.Settings, credentials ports.CloudCredentialPort) *Route53DNSAdapter {
	return &Route53DNSAdapter{federation: federation{credentials}, client: dns.NewRoute53(settings)}
}

func (a *Route53DNSAdapter) change(ctx context.Context, zone ports.DNSZone, action string, rec contracts.DNSRecord) error {
	return instrument.ClientSpan(ctx, "route53.change_record", func(ctx context.Context) error {
		cred, err := a.credential(ctx, zone)
		if err != nil {
			return err
		}
		return mapDNSError(a.client.Change(ctx, cred, zone.ZoneRef, action, toClientRecord(rec)))
	})
}

func (a *Route53DNSAdapter) UpsertRecord(ctx context.Context, zone ports.DNSZone, rec contracts.DNSRecord) error {
	return a.change(ctx, zone, dns.Route53Upsert, rec)
}

func (a *Route53DNSAdapter) DeleteRecord(ctx context.Context, zone ports.DNSZone, rec contracts.DNSRecord) error {
	return a.change(ctx, zone, dns.Route53Delete, rec)
}

func (a *Route53DNSAdapter) ListRecords(ctx context.Context, zone ports.DNSZone, name string) ([]contracts.DNSRecord, error) {
	return instrument.ClientSpanResult(ctx, "route53.list_records", func(ctx context.Context) ([]contracts.DNSRecord, error) {
		cred, err := a.credential(ctx, zone)
		if err != nil {
			return nil, err
		}
		records, err := a.client.List(ctx, cred, zone.ZoneRef, name)
		return fromClientRecords(records), mapDNSError(err)
	})
}
