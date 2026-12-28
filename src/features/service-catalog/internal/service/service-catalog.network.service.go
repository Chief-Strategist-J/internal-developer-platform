package service

import (
	"context"
	"strings"

	contracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type NetworkDeps struct {
	Core      *ServiceCatalogService
	Domains   ports.NetworkDomainRepositoryPort
	Records   ports.DNSRecordRepositoryPort
	Providers map[string]ports.DNSProviderPort
	Gateways  ports.GatewayAttachmentPort
}

type NetworkService struct{ NetworkDeps }

func NewNetworkService(deps NetworkDeps) *NetworkService { return &NetworkService{deps} }

type VersionedDomain struct {
	Key     ports.DomainKey
	IfMatch string
}

func (s *NetworkService) Get(ctx context.Context, key ports.DomainKey) (contracts.NetworkDomain, error) {
	if !rules.IsValidDomainID(key.DomainID) {
		return contracts.NetworkDomain{}, instrument.FromExternal(sharedErrors.NewValidationError("id must match ^dom_[0-9a-f]{26}$"))
	}
	return s.Domains.GetNetworkDomain(ctx, key)
}

func (s *NetworkService) getAtVersion(ctx context.Context, in VersionedDomain) (contracts.NetworkDomain, error) {
	want, err := rules.ParseIfMatchVersion(in.IfMatch)
	if err != nil {
		return contracts.NetworkDomain{}, instrument.FromExternal(err)
	}
	cur, err := s.Get(ctx, in.Key)
	if err == nil && cur.Version != want {
		err = instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match does not match the current version"))
	}
	return cur, err
}

func (s *NetworkService) List(ctx context.Context, tenantID string, page ports.PageQuery) ([]contracts.NetworkDomain, error) {
	return s.Domains.ListNetworkDomains(ctx, tenantID, page)
}

func (s *NetworkService) Create(ctx context.Context, tenantID string, req contracts.CreateNetworkDomainRequest) (contracts.NetworkDomain, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"network_domain_create", func(ctx context.Context) (contracts.NetworkDomain, error) {
		req.Hostname = strings.ToLower(strings.TrimSpace(req.Hostname))
		if err := rules.ValidateCreateNetworkDomain(req); err != nil {
			return contracts.NetworkDomain{}, instrument.FromExternal(err)
		}
		if req.AppID != "" {
			if err := s.Core.ensureAppExists(ctx, tenantID, req.AppID); err != nil {
				return contracts.NetworkDomain{}, err
			}
			if err := s.Core.enforceDomainQuota(ctx, tenantID, req.AppID); err != nil {
				return contracts.NetworkDomain{}, err
			}
		}
		domain := s.newNetworkDomain(req)
		return domain, s.Domains.CreateNetworkDomain(ctx, tenantID, domain)
	})
}

func (s *NetworkService) newNetworkDomain(req contracts.CreateNetworkDomainRequest) contracts.NetworkDomain {
	now := s.Core.clock.Now().UTC()
	return contracts.NetworkDomain{
		ID: newDomainHexID("dom"), AppID: req.AppID, Hostname: req.Hostname, Environment: req.Environment,
		TargetPort: req.TargetPort, Status: "PENDING_VERIFICATION", DNSProvider: req.DNSProvider,
		DNSZoneRef: req.DNSZoneRef, CloudConnectionID: req.CloudConnectionID,
		Primary: req.Primary != nil && *req.Primary, RedirectToHTTPS: req.RedirectToHTTPS == nil || *req.RedirectToHTTPS,
		Verification: s.Core.newVerification(req.Hostname), Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func domainEvent(id, change string) ports.DomainOutboxEvent {
	return ports.DomainOutboxEvent{
		AggregateType: "app_domain", AggregateID: id, EventType: "service-catalog.domain." + change + ".v1",
		Payload: map[string]any{"domainId": id},
	}
}

func (s *NetworkService) Update(ctx context.Context, in VersionedDomain, req contracts.UpdateNetworkDomainRequest) (contracts.NetworkDomain, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"network_domain_update", func(ctx context.Context) (contracts.NetworkDomain, error) {
		cur, err := s.getAtVersion(ctx, in)
		if err != nil {
			return cur, err
		}
		next, err := rules.ApplyNetworkDomainPatch(cur, req)
		if err != nil {
			return cur, instrument.FromExternal(err)
		}
		if rules.BindingChanged(cur, next) {
			if err := s.requireNoPublishedRecords(ctx, in.Key); err != nil {
				return cur, err
			}
		}
		return s.Domains.UpdateNetworkDomain(ctx, in.Key.TenantID, next, domainEvent(next.ID, "updated"))
	})
}

func (s *NetworkService) requireNoPublishedRecords(ctx context.Context, key ports.DomainKey) error {
	count, err := s.Domains.CountPublishedRecords(ctx, key)
	if err == nil && count > 0 {
		err = instrument.FromExternal(sharedErrors.NewConflictError("delete the published DNS records before changing the DNS provider or zone"))
	}
	return err
}

func (s *NetworkService) Delete(ctx context.Context, in VersionedDomain) (contracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"network_domain_delete", func(ctx context.Context) (contracts.DomainAsyncOperation, error) {
		cur, err := s.getAtVersion(ctx, in)
		if err != nil {
			return contracts.DomainAsyncOperation{}, err
		}
		if cur.GatewayID != "" {
			return contracts.DomainAsyncOperation{}, instrument.FromExternal(sharedErrors.NewConflictError("detach the domain from its gateway first"))
		}
		if err := s.Domains.DeleteNetworkDomain(ctx, in.Key, cur.Version, domainEvent(cur.ID, "deleted")); err != nil {
			return contracts.DomainAsyncOperation{}, err
		}
		return s.completed("domain.delete", "domain", cur.ID), nil
	})
}

func (s *NetworkService) completed(kind, resourceType, resourceID string) contracts.DomainAsyncOperation {
	op := s.Core.newDomainOp(kind, resourceType, resourceID, "")
	op.Status, op.StatusURL = "SUCCEEDED", s.Core.domParams.AsyncOperationPathPrefix+op.ID
	return op
}

func (s *NetworkService) Verify(ctx context.Context, key ports.DomainKey) (contracts.NetworkDomain, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"network_domain_verify", func(ctx context.Context) (contracts.NetworkDomain, error) {
		cur, err := s.Get(ctx, key)
		if err != nil {
			return cur, err
		}
		if s.Core.dnsVerifier == nil || cur.Verification == nil {
			return cur, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("domain ownership cannot be checked"))
		}
		ok, err := s.Core.dnsVerifier.VerifyTXTRecord(ctx, cur.Verification.RecordName, cur.Verification.ExpectedValue)
		if err != nil {
			return cur, err
		}
		if recordVerification(cur.Verification, ok, s.Core.clock.Now().UTC()) && cur.Status != "ACTIVE" {
			cur.Status = "VERIFIED"
		}
		return s.Domains.UpdateNetworkDomain(ctx, key.TenantID, cur, domainEvent(cur.ID, "verified"))
	})
}

func (s *NetworkService) CertificateStatus(ctx context.Context, key ports.DomainKey) (contracts.CertificateStatusView, error) {
	if !rules.IsValidDomainID(key.DomainID) {
		return contracts.CertificateStatusView{}, instrument.FromExternal(sharedErrors.NewValidationError("id must match ^dom_[0-9a-f]{26}$"))
	}
	return s.Domains.GetCertificateStatus(ctx, key)
}

func (s *NetworkService) requireGateways() error {
	if s.Gateways == nil {
		return instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("gateway routing is not available"))
	}
	return nil
}

func (s *NetworkService) AttachGateway(ctx context.Context, key ports.DomainKey, gatewayID string) (contracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"domain_gateway_attach", func(ctx context.Context) (contracts.DomainAsyncOperation, error) {
		var none contracts.DomainAsyncOperation
		if err := rules.ValidateGatewayID(gatewayID); err != nil {
			return none, instrument.FromExternal(err)
		}
		cur, err := s.Get(ctx, key)
		if err != nil {
			return none, err
		}
		if err := rules.CanAttachGateway(cur, gatewayID); err != nil {
			return none, instrument.FromExternal(err)
		}
		if err := s.requireGateways(); err != nil {
			return none, err
		}
		if _, err := s.Gateways.AttachDomain(ctx, key.TenantID, cur.Hostname, gatewayID); err != nil {
			return none, err
		}
		cur.GatewayID = gatewayID
		_, err = s.Domains.UpdateNetworkDomain(ctx, key.TenantID, cur, domainEvent(cur.ID, "gateway_attached"))
		return s.completed("domain.gateway.attach", "domain", cur.ID), err
	})
}

func (s *NetworkService) DetachGateway(ctx context.Context, in VersionedDomain) (contracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, contracts.SpanServicePrefix+"domain_gateway_detach", func(ctx context.Context) (contracts.DomainAsyncOperation, error) {
		var none contracts.DomainAsyncOperation
		cur, err := s.getAtVersion(ctx, in)
		if err != nil {
			return none, err
		}
		if cur.GatewayID == "" {
			return none, instrument.FromExternal(sharedErrors.NewConflictError("domain is not attached to a gateway"))
		}
		if err := s.requireGateways(); err != nil {
			return none, err
		}
		if _, err := s.Gateways.DetachDomain(ctx, in.Key.TenantID, cur.Hostname, cur.GatewayID); err != nil {
			return none, err
		}
		cur.GatewayID = ""
		_, err = s.Domains.UpdateNetworkDomain(ctx, in.Key.TenantID, cur, domainEvent(cur.ID, "gateway_detached"))
		return s.completed("domain.gateway.detach", "domain", cur.ID), err
	})
}
