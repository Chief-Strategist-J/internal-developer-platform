package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type RecordRef struct {
	Key      ports.DomainKey
	RecordID string
	IfMatch  string
}

type zoneAccess struct {
	zone     ports.DNSZone
	provider ports.DNSProviderPort
}

func (s *NetworkService) access(ctx context.Context, tenantID string, d contracts.NetworkDomain) (zoneAccess, error) {
	provider := s.Providers[d.DNSProvider]
	if provider == nil {
		return zoneAccess{}, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("the DNS provider is not available"))
	}
	settings, err := s.requiredSettings(ctx, tenantID)
	if err != nil {
		return zoneAccess{}, err
	}
	zone := ports.DNSZone{
		TenantID: tenantID, Provider: d.DNSProvider, ZoneRef: d.DNSZoneRef, CloudConnectionID: d.CloudConnectionID,
		Region: settings.Route53SigningRegion, RequestsPerSecond: settings.RequestsPerSecond,
	}
	return zoneAccess{zone: zone, provider: provider}, nil
}

func (z zoneAccess) existing(ctx context.Context, rec contracts.DNSRecord) ([]contracts.DNSRecord, error) {
	all, err := z.provider.ListRecords(ctx, z.zone, rec.Name)
	return slices.DeleteFunc(all, func(r contracts.DNSRecord) bool { return r.Type != rec.Type }), err
}

func (z zoneAccess) holds(ctx context.Context, desired contracts.DNSRecord) bool {
	existing, err := z.existing(ctx, desired)
	return err == nil && len(existing) == 1 && existing[0].TTL == desired.TTL && rules.SameValues(existing[0].Values, desired.Values)
}

func (s *NetworkService) ListRecords(ctx context.Context, key ports.DomainKey, page ports.PageQuery) ([]contracts.DNSRecord, error) {
	if _, err := s.Get(ctx, key); err != nil {
		return nil, err
	}
	return s.Records.ListDomainRecords(ctx, key, page)
}

func (s *NetworkService) CreateRecord(ctx context.Context, key ports.DomainKey, req contracts.CreateDNSRecordRequest) (contracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"dns_record_create", func(ctx context.Context) (contracts.DomainAsyncOperation, error) {
		var none contracts.DomainAsyncOperation
		domain, err := s.Get(ctx, key)
		if err != nil {
			return none, err
		}
		rec := contracts.DNSRecord{
			ID: newDomainHexID("dnsr"), DomainID: domain.ID, Type: req.Type, Values: req.Values, TTL: req.TTL,
			Name:      strings.TrimSuffix(strings.ToLower(strings.TrimSpace(req.Name)), "."),
			Ownership: rules.OwnershipPlatform, State: rules.RecordPending, Version: 1,
		}
		access, err := s.writable(ctx, ports.DomainKey{TenantID: key.TenantID, DomainID: domain.ID}, domain, rec)
		if err != nil {
			return none, err
		}
		if err := s.Records.CreateRecord(ctx, key.TenantID, rec); err != nil {
			return none, err
		}
		return s.completed("dns_record.create", "dns_record", rec.ID), s.publish(ctx, access, rec, rec)
	})
}

func (s *NetworkService) writable(ctx context.Context, key ports.DomainKey, d contracts.NetworkDomain, rec contracts.DNSRecord) (zoneAccess, error) {
	if err := rules.RecordWritable(d, rec); err != nil {
		return zoneAccess{}, instrument.FromExternal(err)
	}
	if err := rules.ValidateRecord(d.Hostname, rec); err != nil {
		return zoneAccess{}, instrument.FromExternal(err)
	}
	return s.access(ctx, key.TenantID, d)
}

func (s *NetworkService) publish(ctx context.Context, access zoneAccess, prev, desired contracts.DNSRecord) error {
	existing, err := access.existing(ctx, desired)
	if err != nil {
		return err
	}
	tenantID := access.zone.TenantID
	if !rules.CanOverwrite(prev, desired, existing) {
		desired.State = rules.RecordFailed
		_, err = s.Records.UpdateRecord(ctx, tenantID, desired)
		return errors.Join(instrument.FromExternal(sharedErrors.NewConflictError("this record already exists at the DNS provider and is not owned by the platform")), err)
	}
	desired.State = rules.RecordPending
	marked, err := s.Records.UpdateRecord(ctx, tenantID, desired)
	if err != nil {
		return err
	}
	if err := access.provider.UpsertRecord(ctx, access.zone, marked); err != nil && !access.holds(ctx, marked) {
		return errors.Join(err, s.markFailure(ctx, tenantID, prev, marked, err))
	}
	marked.State = rules.RecordApplied
	_, err = s.Records.UpdateRecord(ctx, tenantID, marked)
	return err
}

func (s *NetworkService) markFailure(ctx context.Context, tenantID string, prev, marked contracts.DNSRecord, cause error) error {
	if !errors.Is(cause, ports.ErrDNSOutcomeUnknown) {
		return s.markRefused(ctx, tenantID, prev, marked, cause)
	}
	marked.State = rules.RecordUnconfirmed
	_, err := s.Records.UpdateRecord(ctx, tenantID, marked)
	return err
}

func (s *NetworkService) markRefused(ctx context.Context, tenantID string, prev, marked contracts.DNSRecord, cause error) error {
	var appErr *sharedErrors.ApplicationError
	if rules.OwnedAtProvider(prev) || !errors.As(cause, &appErr) || appErr.Retryable {
		return nil
	}
	marked.State = rules.RecordFailed
	_, err := s.Records.UpdateRecord(ctx, tenantID, marked)
	return err
}

func (s *NetworkService) recordAtVersion(ctx context.Context, ref RecordRef) (contracts.NetworkDomain, contracts.DNSRecord, error) {
	var rec contracts.DNSRecord
	want, err := rules.ParseIfMatchVersion(ref.IfMatch)
	if err != nil {
		return contracts.NetworkDomain{}, rec, instrument.FromExternal(err)
	}
	if !rules.IsValidRecordID(ref.RecordID) {
		return contracts.NetworkDomain{}, rec, instrument.FromExternal(sharedErrors.NewValidationError("recordId must match ^dnsr_[0-9a-f]{26}$"))
	}
	domain, err := s.Get(ctx, ref.Key)
	if err != nil {
		return domain, rec, err
	}
	rec, err = s.Records.GetRecord(ctx, ref.Key, ref.RecordID)
	if err == nil && rec.Version != want {
		err = instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match does not match the current version"))
	}
	return domain, rec, err
}

func (s *NetworkService) UpdateRecord(ctx context.Context, ref RecordRef, req contracts.UpdateDNSRecordRequest) (contracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"dns_record_update", func(ctx context.Context) (contracts.DomainAsyncOperation, error) {
		var none contracts.DomainAsyncOperation
		domain, prev, err := s.recordAtVersion(ctx, ref)
		if err != nil {
			return none, err
		}
		if prev.State == rules.RecordDeletePending {
			return none, instrument.FromExternal(sharedErrors.NewConflictError("this record is being deleted"))
		}
		desired := prev
		if req.TTL != nil {
			desired.TTL = *req.TTL
		}
		if req.Values != nil {
			desired.Values = req.Values
		}
		access, err := s.writable(ctx, ref.Key, domain, desired)
		if err != nil {
			return none, err
		}
		return s.completed("dns_record.update", "dns_record", prev.ID), s.publish(ctx, access, prev, desired)
	})
}

func (s *NetworkService) DeleteRecord(ctx context.Context, ref RecordRef) (contracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"dns_record_delete", func(ctx context.Context) (contracts.DomainAsyncOperation, error) {
		var none contracts.DomainAsyncOperation
		domain, rec, err := s.recordAtVersion(ctx, ref)
		if err != nil {
			return none, err
		}
		if rec.Ownership == rules.OwnershipTerraform {
			return none, instrument.FromExternal(rules.RecordWritable(domain, rec))
		}
		if rules.OwnedAtProvider(rec) {
			if rec, err = s.withdraw(ctx, ref.Key.TenantID, domain, rec); err != nil {
				return none, err
			}
		}
		return s.completed("dns_record.delete", "dns_record", rec.ID), s.Records.DeleteRecord(ctx, ref.Key, rec)
	})
}

func (s *NetworkService) withdraw(ctx context.Context, tenantID string, d contracts.NetworkDomain, rec contracts.DNSRecord) (contracts.DNSRecord, error) {
	if err := rules.RecordWritable(d, rec); err != nil {
		return rec, instrument.FromExternal(err)
	}
	access, err := s.access(ctx, tenantID, d)
	if err != nil {
		return rec, err
	}
	rec.State = rules.RecordDeletePending
	marked, err := s.Records.UpdateRecord(ctx, tenantID, rec)
	if err != nil {
		return rec, err
	}
	existing, err := access.existing(ctx, marked)
	if err != nil || len(existing) == 0 {
		return marked, err
	}
	return marked, access.provider.DeleteRecord(ctx, access.zone, existing[0])
}
