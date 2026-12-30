/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION DNS RECORD (V.3 role 09)

 1. Role:
    - Points an application hostname at its server through the tenant's saved DNS provider settings.
 2. Invariants:
    - A record the platform did not create is never changed or deleted.
    - Ownership is stored before the provider call, so a lost response does not orphan the record.
*/
package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
	"internal-developer-platform/src/features/server-deployment/internal/domain/rules"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func dnsState(app contracts.App, r contracts.DNSRecord, state, detail string) contracts.DNSState {
	return contracts.DNSState{
		AppID: app.ID, Hostname: app.Hostname, State: state, Detail: detail,
		Provider: r.Provider, ZoneRef: r.Zone, CloudConnectionID: r.ConnectionID, Type: r.Type, Value: r.Value,
	}
}

func (s *Service) entries(ctx context.Context, tenantID string, r contracts.DNSRecord, name string) ([]contracts.DNSEntry, error) {
	entries, err := s.dns.List(ctx, tenantID, r, name)
	return rules.Addressing(entries), err
}

func (s *Service) DNS(ctx context.Context, tenantID, appID string) (contracts.DNSState, error) {
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	app, err := s.store.App(ctx, tenantID, appID)
	if err != nil {
		return contracts.DNSState{}, err
	}
	srv, err := s.store.Server(ctx, tenantID, app.ServerID)
	if err != nil {
		return contracts.DNSState{}, err
	}
	if app.DNS.Provider == "" {
		return dnsState(app, app.DNS, contracts.DNSNotConfigured, "create the record here, or point the hostname at "+srv.Host), nil
	}
	entries, err := s.entries(ctx, tenantID, app.DNS, app.Hostname)
	switch {
	case err != nil:
		return contracts.DNSState{}, err
	case len(entries) == 0:
		return dnsState(app, app.DNS, contracts.DNSMissing, "the record is gone from the zone; save it again"), nil
	case !rules.SameRecord(entries, app.DNS):
		return dnsState(app, app.DNS, contracts.DNSConflict, "the record was changed outside the platform"), nil
	case !s.pointsAt(ctx, app.Hostname, srv.Host):
		return dnsState(app, app.DNS, contracts.DNSPending, "the record exists but the name does not resolve to the server yet"), nil
	}
	return dnsState(app, app.DNS, contracts.DNSActive, ""), nil
}

func (s *Service) SaveDNS(ctx context.Context, a contracts.Actor, appID string, req contracts.SaveDNSRequest) (contracts.DNSState, error) {
	none := contracts.DNSState{}
	if err := rules.SaveDNS(req); err != nil {
		return none, err
	}
	ctx, cancel := context.WithTimeout(ctx, seconds(s.cfg.CommandTimeoutSeconds))
	defer cancel()
	app, err := s.store.App(ctx, a.TenantID, appID)
	if err != nil {
		return none, err
	}
	if rules.RecordType(app.Hostname) != "CNAME" {
		return none, sharedErrors.NewRuleViolationError("HOSTNAME_IS_AN_ADDRESS", "an IP address needs no DNS record")
	}
	srv, err := s.store.Server(ctx, a.TenantID, app.ServerID)
	if err != nil {
		return none, err
	}
	want := contracts.DNSRecord{
		Provider: req.Provider, Zone: strings.TrimSpace(req.ZoneRef), ConnectionID: strings.TrimSpace(req.CloudConnectionID),
		Type: rules.RecordType(srv.Host), Value: strings.ToLower(srv.Host),
	}
	if want.Type == "CNAME" && strings.EqualFold(want.Value, app.Hostname) {
		return none, sharedErrors.NewRuleViolationError("HOSTNAME_IS_THE_SERVER", "the hostname is the server's own name")
	}
	found, err := s.entries(ctx, a.TenantID, want, app.Hostname)
	if err != nil {
		return none, err
	}
	owned := app.DNS.Provider == want.Provider && app.DNS.Zone == want.Zone && rules.SameRecord(found, app.DNS)
	switch {
	case len(found) == 0:
	case owned:
		// A record set of another type cannot be patched into place.
		if app.DNS.Type != want.Type {
			if err = s.dns.Delete(ctx, a.TenantID, app.DNS, app.Hostname, found[0].TTL); err != nil {
				return none, err
			}
		}
	case rules.SameRecord(found, want):
		return dnsState(app, want, contracts.DNSActive, "a record not created by the platform already points to the server; it was left unchanged"), nil
	default:
		return none, sharedErrors.NewConflictError("the hostname already has a record the platform did not create; it was not changed")
	}
	previous := app.DNS
	if previous.Provider != "" && (previous.Provider != want.Provider || previous.Zone != want.Zone) {
		s.dropDNS(ctx, a.TenantID, app)
		previous = contracts.DNSRecord{}
	}
	e := event(a, contracts.EventDNSRequested, contracts.AggregateApp, appID)
	if err = s.store.SetDNS(ctx, a.TenantID, appID, want, e); err != nil {
		return none, err
	}
	if err = s.dns.Upsert(ctx, a.TenantID, want, app.Hostname, req.TTL); err != nil {
		after := context.WithoutCancel(ctx)
		if left, listErr := s.entries(after, a.TenantID, want, app.Hostname); listErr == nil && !rules.SameRecord(left, want) {
			if setErr := s.store.SetDNS(after, a.TenantID, appID, previous, e); setErr != nil {
				instrument.Log(after, observability.LogLevelWarn, "dns ownership could not be reverted", observability.String("error", setErr.Error()))
			}
		}
		return none, err
	}
	return s.DNS(ctx, a.TenantID, appID)
}

// dropDNS removes the record only while it is still exactly what the platform wrote.
func (s *Service) dropDNS(ctx context.Context, tenantID string, app contracts.App) {
	if app.DNS.Provider == "" {
		return
	}
	found, err := s.entries(ctx, tenantID, app.DNS, app.Hostname)
	if err == nil && rules.SameRecord(found, app.DNS) {
		err = s.dns.Delete(ctx, tenantID, app.DNS, app.Hostname, found[0].TTL)
	}
	if err != nil {
		instrument.Log(ctx, observability.LogLevelWarn, "dns record could not be removed", observability.String("error", err.Error()))
	}
}
