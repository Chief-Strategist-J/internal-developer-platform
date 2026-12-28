package service

import (
	"context"
	"errors"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *NetworkService) DNSSettings(ctx context.Context, tenantID string) (contracts.DNSSettings, error) {
	return s.Records.GetDNSSettings(ctx, tenantID)
}

func (s *NetworkService) SaveDNSSettings(ctx context.Context, tenantID string, in contracts.DNSSettings) (contracts.DNSSettings, error) {
	if err := rules.ValidateDNSSettings(in); err != nil {
		return contracts.DNSSettings{}, instrument.FromExternal(err)
	}
	return s.Records.SaveDNSSettings(ctx, tenantID, in)
}

func (s *NetworkService) requiredSettings(ctx context.Context, tenantID string) (contracts.DNSSettings, error) {
	settings, err := s.Records.GetDNSSettings(ctx, tenantID)
	if sharedErrors.IsNotFoundError(err) {
		return settings, instrument.FromExternal(sharedErrors.NewRuleViolationError("DNS_SETTINGS_MISSING", "a platform administrator must set the DNS settings first"))
	}
	return settings, err
}

func (s *NetworkService) ReconcileRecords(ctx context.Context) error {
	unsettled, err := s.Records.ListUnsettledRecords(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, item := range unsettled {
		failures = append(failures, s.reconcile(ctx, item))
	}
	return errors.Join(failures...)
}

func (s *NetworkService) reconcile(ctx context.Context, item ports.UnsettledRecord) error {
	domain, err := s.Domains.GetNetworkDomain(ctx, item.Key)
	if err != nil {
		return err
	}
	rec, err := s.Records.GetRecord(ctx, item.Key, item.RecordID)
	if err != nil {
		return err
	}
	access, err := s.access(ctx, item.Key.TenantID, domain)
	if err != nil {
		return err
	}
	if rec.State == rules.RecordDeletePending {
		return s.finishDelete(ctx, item.Key, access, rec)
	}
	return s.confirm(ctx, access, rec)
}

func (s *NetworkService) confirm(ctx context.Context, access zoneAccess, rec contracts.DNSRecord) error {
	existing, err := access.existing(ctx, rec)
	if err != nil {
		return err
	}
	rec.State = rules.SettledState(rec, existing)
	_, err = s.Records.UpdateRecord(ctx, access.zone.TenantID, rec)
	return err
}

func (s *NetworkService) finishDelete(ctx context.Context, key ports.DomainKey, access zoneAccess, rec contracts.DNSRecord) error {
	existing, err := access.existing(ctx, rec)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		if err := access.provider.DeleteRecord(ctx, access.zone, existing[0]); err != nil {
			return err
		}
	}
	return s.Records.DeleteRecord(ctx, key, rec)
}
