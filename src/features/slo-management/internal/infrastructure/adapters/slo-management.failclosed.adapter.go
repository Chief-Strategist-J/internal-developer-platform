/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAIL-CLOSED INTEGRATION ADAPTERS (G-11, I-19)

 1. Role:
    - Implements fail-closed PrometheusQueryPort and IncidentNotifierPort when external
      endpoints or resilience limits are unconfigured in ModuleDeps.
 2. Invariants:
    - Never returns synthetic success or 0% error rate; returns kernel.PortErrorUnavailable.
    - Zero comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"context"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type FailClosedPrometheusAdapter struct{}

var _ ports.PrometheusQueryPort = (*FailClosedPrometheusAdapter)(nil)

func NewFailClosedPrometheusAdapter() *FailClosedPrometheusAdapter {
	return &FailClosedPrometheusAdapter{}
}

func (a *FailClosedPrometheusAdapter) QuerySLIMetrics(ctx context.Context, _ ports.PromQLSampleInput) (contracts.SLIMetricSample, error) {
	return contracts.SLIMetricSample{}, instrument.FromExternal(&kernel.PortError{
		Kind: kernel.PortErrorUnavailable, Message: "prometheus endpoint is not configured (fail-closed)", Retryable: true,
	})
}

type FailClosedNotifierAdapter struct{}

var _ ports.IncidentNotifierPort = (*FailClosedNotifierAdapter)(nil)

func NewFailClosedNotifierAdapter() *FailClosedNotifierAdapter {
	return &FailClosedNotifierAdapter{}
}

func (a *FailClosedNotifierAdapter) DispatchAlert(ctx context.Context, _ ports.DispatchAlertInput) (ports.DispatchAlertResult, error) {
	return ports.DispatchAlertResult{Status: contracts.DispatchStatusFailedTerminal}, instrument.FromExternal(&kernel.PortError{
		Kind: kernel.PortErrorUnavailable, Message: "incident notifier endpoint is not configured (fail-closed)", Retryable: true,
	})
}
