/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY METRICS & BRIDGE PORTS (V.3 role 08)

 1. Role:
    - Outbound ports for Prometheus metrics/alerts, app existence lookup, and Docker host stats.
 2. Invariants:
    - Zero inline comments below this header.
*/
package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type MetricsAlertStore interface {
	QueryRange(ctx context.Context, tenantID, promQL string, window contracts.MetricWindow) ([]contracts.MetricPoint, error)
	QueryInstantUp(ctx context.Context, tenantID, appID string) (map[string]string, error)
	ListAppAlerts(ctx context.Context, tenantID, appID, status string) ([]contracts.AppAlert, error)
}

type ObsAppLookupPort interface {
	ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error)
}

type DockerHostMetricsPort interface {
	GetDockerHostStats(ctx context.Context, tenantID, hostID string) ([]contracts.MetricSeries, error)
}
