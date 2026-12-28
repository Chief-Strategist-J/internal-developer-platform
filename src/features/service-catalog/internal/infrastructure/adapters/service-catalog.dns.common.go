package adapters

import (
	"context"
	"errors"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/dns"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type federation struct {
	credentials ports.CloudCredentialPort
}

func (f federation) credential(ctx context.Context, zone ports.DNSZone) (dns.Credential, error) {
	if f.credentials == nil {
		return dns.Credential{}, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("cloud credential federation is not available"))
	}
	c, err := f.credentials.FederatedCredential(ctx, zone.TenantID, zone.CloudConnectionID)
	if err != nil {
		return dns.Credential{}, err
	}
	return dns.Credential{
		ProjectID: c.ProjectID, Token: c.Token, AccessKey: c.AccessKey, SecretKey: c.SecretKey,
		Account: zone.TenantID, Region: zone.Region, RequestsPerSecond: zone.RequestsPerSecond,
	}, nil
}

func mapDNSError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, dns.ErrRefused):
		return instrument.FromExternal(sharedErrors.NewRuleViolationError("DNS_PROVIDER_REFUSED", "the DNS provider refused the change; check the zone and the role permissions"))
	case errors.Is(err, dns.ErrRateLimited):
		return instrument.FromExternal(sharedErrors.NewDownstreamRateLimitedError("the DNS provider is rate limiting requests"))
	}
	return instrument.FromExternal(errors.Join(sharedErrors.NewDownstreamUnavailableError("the DNS provider could not be reached"), ports.ErrDNSOutcomeUnknown, err))
}

func toClientRecord(r contracts.DNSRecord) dns.Record {
	return dns.Record{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values}
}

func fromClientRecords(in []dns.Record) []contracts.DNSRecord {
	out := make([]contracts.DNSRecord, 0, len(in))
	for _, r := range in {
		out = append(out, contracts.DNSRecord{Name: r.Name, Type: r.Type, TTL: r.TTL, Values: r.Values})
	}
	return out
}
