/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVICE CATALOG APP DOMAINS & SSL SERVICE (V.3 role 07, G-11)

 1. Role:
    - Orchestrates custom domain CRUD, DNS TXT ownership verification, and TLS certificate issuance/renewal.
 2. Invariants:
    - Service package remains pure: uses s.clock.Now() instead of time.Now(); never imports infra/config.
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below this header.
*/
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	catalogContracts "internal-developer-platform/src/features/service-catalog/internal/contracts"
	"internal-developer-platform/src/features/service-catalog/internal/domain/rules"
	"internal-developer-platform/src/features/service-catalog/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *ServiceCatalogService) ConfigureDomainDependencies(
	domRepo ports.AppDomainRepositoryPort,
	dns ports.DNSVerifierPort,
	tls ports.TLSCertIssuerPort,
	appLookup ports.AppLookupPort,
	params catalogContracts.DomainParams,
) {
	s.domRepo = domRepo
	s.dnsVerifier = dns
	s.tlsIssuer = tls
	s.appLookup = appLookup
	s.domParams = params
}

func (s *ServiceCatalogService) SetSecretRefVerifier(sv ports.SecretRefVerifierPort) {
	s.secretVerifier = sv
}

func (s *ServiceCatalogService) SetAppLookup(al ports.AppLookupPort) {
	s.appLookup = al
}

func newDomainHexID(prefix string) string {
	b := make([]byte, 13)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

func (s *ServiceCatalogService) requireDomRepo() error {
	if s.domRepo == nil {
		return instrument.FromExternal(sharedErrors.NewInternalError("domain repository is not configured"))
	}
	return nil
}

func (s *ServiceCatalogService) ensureAppExists(ctx context.Context, tenantID, appID string) error {
	if !rules.IsValidAppID(appID) {
		return instrument.FromExternal(sharedErrors.NewValidationError("appId must match ^app_[0-9a-f]{26}$").At("appId"))
	}
	if s.appLookup == nil {
		return nil
	}
	ok, err := instrument.SpanResult(ctx, catalogContracts.SpanPortPrefix+"app_lookup", func(ctx context.Context) (bool, error) { return s.appLookup.ApplicationExists(ctx, tenantID, appID) })
	if err != nil {
		return err
	}
	if !ok {
		return instrument.FromExternal(sharedErrors.NewNotFoundError("application not found"))
	}
	return nil
}

func (s *ServiceCatalogService) CreateAppDomain(ctx context.Context, tenantID, appID string, req catalogContracts.CreateDomainRequest) (catalogContracts.AppDomain, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"domain_create", func(ctx context.Context) (catalogContracts.AppDomain, error) {
		if err := s.requireDomRepo(); err != nil {
			return catalogContracts.AppDomain{}, err
		}
		if err := s.ensureAppExists(ctx, tenantID, appID); err != nil {
			return catalogContracts.AppDomain{}, err
		}
		if err := instrument.SpanWithDepth(ctx, catalogContracts.SpanRulesPrefix+"create_domain", instrument.D2, func(context.Context) error { return rules.ValidateCreateDomain(appID, req) }); err != nil {
			return catalogContracts.AppDomain{}, err
		}
		if err := s.enforceDomainQuota(ctx, tenantID, appID); err != nil {
			return catalogContracts.AppDomain{}, err
		}
		dom := s.buildNewAppDomain(tenantID, appID, req)
		evt := ports.DomainOutboxEvent{AggregateType: "app_domain", AggregateID: dom.ID, EventType: "service-catalog.domain.created.v1", Payload: map[string]any{"domainId": dom.ID}}
		return s.domRepo.CreateDomain(ctx, dom, evt)
	})
}

func (s *ServiceCatalogService) enforceDomainQuota(ctx context.Context, tenantID, appID string) error {
	if s.domParams.MaxDomainsPerApp <= 0 {
		return nil
	}
	cnt, err := s.domRepo.CountDomainsByApp(ctx, tenantID, appID)
	if err != nil {
		return err
	}
	if cnt >= s.domParams.MaxDomainsPerApp {
		return instrument.FromExternal(sharedErrors.NewConflictError("application custom domain quota reached"))
	}
	return nil
}

func (s *ServiceCatalogService) buildNewAppDomain(tenantID, appID string, req catalogContracts.CreateDomainRequest) catalogContracts.AppDomain {
	now := s.clock.Now().UTC()
	redirect := true
	if req.RedirectToHTTPS != nil {
		redirect = *req.RedirectToHTTPS
	}
	primary := req.Primary != nil && *req.Primary
	host := strings.ToLower(strings.TrimSpace(req.Hostname))
	return catalogContracts.AppDomain{
		TenantID: tenantID, ID: newDomainHexID("dom"), AppID: appID, Hostname: host,
		Environment: req.Environment, TargetPort: req.TargetPort, Status: "PENDING_VERIFICATION",
		Verification: s.newVerification(host),
		Primary:      primary, RedirectToHTTPS: redirect, Version: 1, CreatedAt: now, UpdatedAt: &now,
	}
}

func (s *ServiceCatalogService) newVerification(host string) *catalogContracts.DomainVerification {
	prefix := s.domParams.DNSRecordPrefix
	if prefix == "" {
		prefix = "_idp-challenge"
	}
	return &catalogContracts.DomainVerification{
		Method: "DNS_TXT", RecordType: "TXT", RecordName: prefix + "." + strings.TrimPrefix(host, "*."),
		ExpectedValue: newDomainHexID("idp-verify"), Status: "PENDING",
	}
}

func (s *ServiceCatalogService) ListAppDomains(ctx context.Context, filter catalogContracts.DomainListFilter) ([]catalogContracts.AppDomain, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"domain_list", func(ctx context.Context) ([]catalogContracts.AppDomain, error) {
		if err := s.requireDomRepo(); err != nil {
			return nil, err
		}
		if err := s.ensureAppExists(ctx, filter.TenantID, filter.AppID); err != nil {
			return nil, err
		}
		return s.domRepo.ListDomains(ctx, filter)
	})
}

func (s *ServiceCatalogService) UpdateAppDomain(ctx context.Context, in catalogContracts.UpdateDomainInput) (catalogContracts.AppDomain, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"domain_update", func(ctx context.Context) (catalogContracts.AppDomain, error) {
		if err := s.requireDomRepo(); err != nil {
			return catalogContracts.AppDomain{}, err
		}
		want, err := instrument.SpanResultWithDepth(ctx, catalogContracts.SpanRulesPrefix+"if_match", instrument.D2, func(context.Context) (int64, error) { return rules.ParseIfMatchVersion(in.IfMatch) })
		if err != nil {
			return catalogContracts.AppDomain{}, err
		}
		cur, err := s.loadDomainForApp(ctx, in.TenantID, in.AppID, in.DomainID)
		if err != nil {
			return catalogContracts.AppDomain{}, err
		}
		if want != cur.Version {
			return catalogContracts.AppDomain{}, instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match does not match current domain version"))
		}
		next, err := instrument.SpanResultWithDepth(ctx, catalogContracts.SpanRulesPrefix+"domain_patch", instrument.D2, func(context.Context) (catalogContracts.AppDomain, error) { return rules.ApplyDomainPatch(cur, in.Req) })
		if err != nil {
			return catalogContracts.AppDomain{}, err
		}
		now := s.clock.Now().UTC()
		next.UpdatedAt = &now
		evt := ports.DomainOutboxEvent{AggregateType: "app_domain", AggregateID: next.ID, EventType: "service-catalog.domain.updated.v1", Payload: map[string]any{"domainId": next.ID}}
		return s.domRepo.UpdateDomain(ctx, next, want, evt)
	})
}

func (s *ServiceCatalogService) DeleteAppDomain(ctx context.Context, tenantID, appID, domainID, ifMatch string) error {
	return instrument.Span(ctx, catalogContracts.SpanServicePrefix+"domain_delete", func(ctx context.Context) error {
		if err := s.requireDomRepo(); err != nil {
			return err
		}
		want, err := instrument.SpanResultWithDepth(ctx, catalogContracts.SpanRulesPrefix+"if_match", instrument.D2, func(context.Context) (int64, error) { return rules.ParseIfMatchVersion(ifMatch) })
		if err != nil {
			return err
		}
		cur, err := s.loadDomainForApp(ctx, tenantID, appID, domainID)
		if err != nil {
			return err
		}
		if want != cur.Version {
			return instrument.FromExternal(sharedErrors.NewPreconditionFailedError("If-Match does not match current domain version"))
		}
		evt := ports.DomainOutboxEvent{AggregateType: "app_domain", AggregateID: cur.ID, EventType: "service-catalog.domain.deleted.v1", Payload: map[string]any{"domainId": cur.ID}}
		return s.domRepo.DeleteDomain(ctx, ports.DeleteDomainInput{TenantID: tenantID, AppID: appID, DomainID: domainID, ExpectedVersion: want, Event: evt})
	})
}

func (s *ServiceCatalogService) VerifyAppDomain(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.AppDomain, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"domain_verify", func(ctx context.Context) (catalogContracts.AppDomain, error) {
		if err := s.requireDomRepo(); err != nil {
			return catalogContracts.AppDomain{}, err
		}
		dom, err := s.loadDomainForApp(ctx, tenantID, appID, domainID)
		if err != nil {
			return catalogContracts.AppDomain{}, err
		}
		if s.dnsVerifier == nil {
			return catalogContracts.AppDomain{}, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("DNS verifier adapter is unavailable"))
		}
		return s.evaluateDomainDNSVerification(ctx, dom)
	})
}

func (s *ServiceCatalogService) evaluateDomainDNSVerification(ctx context.Context, dom catalogContracts.AppDomain) (catalogContracts.AppDomain, error) {
	now := s.clock.Now().UTC()
	ok, err := s.dnsVerifier.VerifyTXTRecord(ctx, dom.Verification.RecordName, dom.Verification.ExpectedValue)
	if err != nil {
		return catalogContracts.AppDomain{}, err
	}
	if recordVerification(dom.Verification, ok, now) {
		dom.Status = "VERIFIED"
	}
	dom.UpdatedAt = &now
	evt := ports.DomainOutboxEvent{AggregateType: "app_domain", AggregateID: dom.ID, EventType: "service-catalog.domain.verified.v1", Payload: map[string]any{"domainId": dom.ID, "verified": ok}}
	return s.domRepo.UpdateDomain(ctx, dom, dom.Version, evt)
}

func recordVerification(v *catalogContracts.DomainVerification, ok bool, now time.Time) bool {
	v.LastCheckedAt = &now
	if !ok {
		v.Status = "FAILED"
		return false
	}
	v.Status, v.VerifiedAt = "VERIFIED", &now
	return true
}

func (s *ServiceCatalogService) IssueDomainCertificate(ctx context.Context, tenantID, appID, domainID string, req catalogContracts.IssueCertificateRequest) (catalogContracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"certificate_issue", func(ctx context.Context) (catalogContracts.DomainAsyncOperation, error) {
		if err := s.requireDomRepo(); err != nil {
			return catalogContracts.DomainAsyncOperation{}, err
		}
		dom, err := s.loadDomainForApp(ctx, tenantID, appID, domainID)
		if err != nil {
			return catalogContracts.DomainAsyncOperation{}, err
		}
		if err := instrument.SpanWithDepth(ctx, catalogContracts.SpanRulesPrefix+"issue_certificate", instrument.D2, func(context.Context) error { return rules.ValidateIssueCertRequest(dom, req) }); err != nil {
			return catalogContracts.DomainAsyncOperation{}, err
		}
		cert, err := s.resolveIssuedCert(ctx, dom, req)
		if err != nil {
			return catalogContracts.DomainAsyncOperation{}, err
		}
		op := s.newDomainOp("SSL_ISSUE", "CERTIFICATE", cert.ID, "/api/v1/apps/"+appID+"/domains/"+domainID+"/ssl")
		evt := ports.DomainOutboxEvent{AggregateType: "certificate", AggregateID: cert.ID, EventType: "service-catalog.certificate.issuance_started.v1", Payload: map[string]any{"certificateId": cert.ID, "domainId": domainID}}
		return s.domRepo.SaveCertificate(ctx, domainID, cert, op, evt)
	})
}

func (s *ServiceCatalogService) resolveIssuedCert(ctx context.Context, dom catalogContracts.AppDomain, req catalogContracts.IssueCertificateRequest) (catalogContracts.Certificate, error) {
	if req.Issuer == "CUSTOM" {
		return s.resolveCustomCert(ctx, dom, req.CustomCertificateRef)
	}
	if s.tlsIssuer == nil {
		return catalogContracts.Certificate{}, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("TLS issuer is unavailable"))
	}
	ch := req.Challenge
	if ch == "" {
		ch = "HTTP_01"
	}
	cert, err := s.tlsIssuer.RequestCertificate(ctx, dom, req.Issuer, ch)
	if err != nil {
		return catalogContracts.Certificate{}, err
	}
	cert.ID = newDomainHexID("crt")
	if req.AutoRenew != nil {
		cert.AutoRenew = *req.AutoRenew
	}
	return cert, nil
}

func (s *ServiceCatalogService) resolveCustomCert(ctx context.Context, dom catalogContracts.AppDomain, ref string) (catalogContracts.Certificate, error) {
	if s.secretVerifier != nil {
		ok, err := instrument.SpanResult(ctx, catalogContracts.SpanPortPrefix+"secret_ref", func(ctx context.Context) (bool, error) { return s.secretVerifier.SecretExists(ctx, dom.TenantID, ref) })
		if err != nil {
			return catalogContracts.Certificate{}, err
		}
		if !ok {
			return catalogContracts.Certificate{}, instrument.FromExternal(sharedErrors.NewNotFoundError("customCertificateRef secret not found"))
		}
	}
	now := s.clock.Now().UTC()
	return catalogContracts.Certificate{
		TenantID: dom.TenantID, ID: newDomainHexID("crt"), DomainID: dom.ID, Status: "ISSUED",
		Issuer: "CUSTOM", AutoRenew: false, LastRenewalAt: &now, SubjectAltNames: []string{dom.Hostname},
	}, nil
}

func (s *ServiceCatalogService) GetDomainCertificate(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.Certificate, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"certificate_get", func(ctx context.Context) (catalogContracts.Certificate, error) {
		if err := s.requireDomRepo(); err != nil {
			return catalogContracts.Certificate{}, err
		}
		if err := s.ensureAppExists(ctx, tenantID, appID); err != nil {
			return catalogContracts.Certificate{}, err
		}
		return s.domRepo.GetCertificateByDomain(ctx, tenantID, appID, domainID)
	})
}

func (s *ServiceCatalogService) RenewDomainCertificate(ctx context.Context, tenantID, appID, domainID string, force bool) (catalogContracts.DomainAsyncOperation, error) {
	return instrument.SpanResult(ctx, catalogContracts.SpanServicePrefix+"certificate_renew", func(ctx context.Context) (catalogContracts.DomainAsyncOperation, error) {
		cert, err := s.GetDomainCertificate(ctx, tenantID, appID, domainID)
		if err != nil {
			return catalogContracts.DomainAsyncOperation{}, err
		}
		now := s.clock.Now().UTC()
		if err := instrument.SpanWithDepth(ctx, catalogContracts.SpanRulesPrefix+"renew_certificate", instrument.D2, func(context.Context) error {
			return rules.CanRenewCertificate(cert, now, s.domParams.CertRenewalWindowDays, force)
		}); err != nil {
			return catalogContracts.DomainAsyncOperation{}, err
		}
		cert.Status, cert.LastRenewalAt = "RENEWING", &now
		op := s.newDomainOp("SSL_RENEW", "CERTIFICATE", cert.ID, "/api/v1/apps/"+appID+"/domains/"+domainID+"/ssl")
		evt := ports.DomainOutboxEvent{AggregateType: "certificate", AggregateID: cert.ID, EventType: "service-catalog.certificate.renewal_started.v1", Payload: map[string]any{"certificateId": cert.ID}}
		return s.domRepo.SaveCertificate(ctx, domainID, cert, op, evt)
	})
}

func (s *ServiceCatalogService) loadDomainForApp(ctx context.Context, tenantID, appID, domainID string) (catalogContracts.AppDomain, error) {
	if err := s.ensureAppExists(ctx, tenantID, appID); err != nil {
		return catalogContracts.AppDomain{}, err
	}
	if !rules.IsValidDomainID(domainID) {
		return catalogContracts.AppDomain{}, instrument.FromExternal(sharedErrors.NewValidationError("domainId must match ^dom_[0-9a-f]{26}$").At("domainId"))
	}
	return s.domRepo.GetDomainByID(ctx, tenantID, appID, domainID)
}

func (s *ServiceCatalogService) newDomainOp(kind, resType, resID, resPath string) catalogContracts.DomainAsyncOperation {
	now := s.clock.Now().UTC()
	id := newDomainHexID("op")
	return catalogContracts.DomainAsyncOperation{
		ID: id, Kind: kind, Status: "ACCEPTED",
		Resource:  catalogContracts.DomainResourceRef{Type: resType, ID: resID, Href: resPath},
		StatusURL: resPath, CreatedAt: now, UpdatedAt: &now,
	}
}
