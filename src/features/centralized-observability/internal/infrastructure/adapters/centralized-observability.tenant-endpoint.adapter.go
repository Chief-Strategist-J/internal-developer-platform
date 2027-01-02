/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TENANT TELEMETRY ENDPOINT

  - A tenant address replaces the platform one, uses the guarded client and gets its own circuit breaker.
*/
package adapters

import (
	"context"
	"strings"
	"sync"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var tenantExecutors sync.Map

// TenantAddress picks the address a tenant typed for one vendor; empty keeps the platform address.
func TenantAddress(a contracts.TelemetryAddresses, vendor string) string {
	if v := map[string]*string{vendorLoki: a.LokiURL, vendorTempo: a.TempoURL, vendorPrometheus: a.PrometheusURL}[vendor]; v != nil {
		return *v
	}
	return ""
}

func (v vendorClient) endpoint(ctx context.Context, tenantID, platform string) (vendorClient, string, error) {
	if v.opts.Tenant == nil {
		return v, platform, nil
	}
	if tenantID == "" {
		return v, "", sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	own, err := v.opts.Tenant(ctx, tenantID, v.name)
	if err != nil || own == "" {
		return v, platform, err
	}
	executor, ok := tenantExecutors.Load(v.name + " " + own)
	if !ok {
		executor, _ = tenantExecutors.LoadOrStore(v.name+" "+own, newExecutor(v.opts.Resilience, v.name))
	}
	v.client, v.executor = v.opts.Guarded, executor.(*resilience.ResilienceExecutor)
	return v, strings.TrimRight(own, "/"), nil
}
