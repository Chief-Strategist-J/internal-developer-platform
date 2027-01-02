/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT SETTINGS SERVICE

  - Saves need the version read (428 when missing, 412 when stale) and are audited.
  - Server health checks are created only for tenants that set defaults; a deleted one is not recreated.
*/
package service

import (
	"context"
	"net"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *OperationsService) telemetryAddresses(ctx context.Context, tenantID string) (contracts.TelemetryAddresses, error) {
	return s.d.Store.TelemetryAddresses(ctx, tenantID)
}

func (s *OperationsService) saveTelemetryAddresses(ctx context.Context, who Actor, ifMatch string, in contracts.TelemetryAddressesInput, allowed []string) (contracts.TelemetryAddresses, error) {
	current, err := s.d.Store.TelemetryAddresses(ctx, who.TenantID)
	if err != nil {
		return current, err
	}
	if err = rules.CheckIfMatch(current.Version > 0, current.Version, ifMatch); err != nil {
		return current, err
	}
	for field, value := range map[string]**string{"lokiUrl": &in.LokiURL, "tempoUrl": &in.TempoURL, "prometheusUrl": &in.PrometheusURL} {
		if *value == nil {
			continue
		}
		trimmed := strings.TrimRight(strings.TrimSpace(**value), "/")
		if resilience.CheckEndpoint(ctx, trimmed, allowed) != nil {
			return current, sharedErrors.NewValidationError(contracts.MsgTelemetryAddress).At(field)
		}
		*value = &trimmed
	}
	saved := entry(who, "telemetry_addresses_saved", "telemetry_addresses", who.TenantID)
	version, err := s.d.Store.SaveTelemetryAddresses(ctx, who.TenantID, in, current.Version, saved)
	return contracts.TelemetryAddresses{LokiURL: in.LokiURL, TempoURL: in.TempoURL, PrometheusURL: in.PrometheusURL, Version: version}, err
}

func (s *OperationsService) checkDefaults(ctx context.Context, tenantID string) (contracts.CheckDefaults, error) {
	return s.d.Store.CheckDefaults(ctx, tenantID)
}

func (s *OperationsService) saveCheckDefaults(ctx context.Context, who Actor, ifMatch string, in contracts.CheckDefaultsInput) (contracts.CheckDefaults, error) {
	current, err := s.d.Store.CheckDefaults(ctx, who.TenantID)
	if err != nil {
		return current, err
	}
	if err = rules.CheckIfMatch(current.Version > 0, current.Version, ifMatch); err != nil {
		return current, err
	}
	if field := rules.InvalidCheckDefault(in); field != "" {
		return current, sharedErrors.NewValidationError(contracts.MsgCheckDefaults).At(field)
	}
	saved := entry(who, "check_defaults_saved", "check_defaults", who.TenantID)
	version, err := s.d.Store.SaveCheckDefaults(ctx, who.TenantID, in, current.Version, saved)
	return contracts.CheckDefaults{TenantID: who.TenantID, CheckDefaultsInput: in, Version: version}, err
}

func (s *OperationsService) adoptServerChecks(ctx context.Context) error {
	if s.d.Servers == nil {
		return nil
	}
	after := ""
	for {
		page, err := s.d.Store.AllCheckDefaults(ctx, after, s.d.Settings.WorkerBatch)
		if err != nil {
			return err
		}
		for _, d := range page {
			if err := s.adoptServers(ctx, d); err != nil {
				instrument.Log(ctx, observability.LogLevelWarn, "server health checks were not created", observability.Field{Key: "id", Value: d.TenantID})
			}
		}
		if len(page) < s.d.Settings.WorkerBatch {
			return nil
		}
		after = page[len(page)-1].TenantID
	}
}

func (s *OperationsService) adoptServers(ctx context.Context, d contracts.CheckDefaults) error {
	hosts, err := s.registeredHosts(ctx, d.TenantID)
	if err != nil || len(hosts) == 0 {
		return err
	}
	tenants, ids := make([]string, len(hosts)), make([]string, len(hosts))
	for i, h := range hosts {
		tenants[i], ids[i] = d.TenantID, mirrorID(d.TenantID, "server/"+h.ID)
	}
	known, err := s.d.Store.Known(ctx, tenants, ids)
	if err != nil {
		return err
	}
	for i, h := range hosts {
		if known[ids[i]] {
			continue
		}
		spec := contracts.HealthCheckSpec{Name: h.Name, Type: contracts.CheckTCP, Module: contracts.BlackboxModuleTCP,
			Target: net.JoinHostPort(h.Host, strconv.Itoa(d.TCPPort)), ServerID: h.ID, PeriodSeconds: d.PeriodSeconds,
			TimeoutSeconds: d.TimeoutSeconds, FailureThreshold: d.FailureThreshold, SuccessThreshold: d.SuccessThreshold}
		if err := s.storeCheck(ctx, ids[i], d.TenantID, spec); err != nil {
			instrument.Log(ctx, observability.LogLevelWarn, "server health check was not created", observability.Field{Key: "id", Value: h.ID})
		}
	}
	return nil
}
