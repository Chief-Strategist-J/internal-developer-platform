/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY PUBLIC SURFACE (V.3 role 13, X-05)

 1. Role:
    - Exports only the module, BuildModule, consumer bridge interfaces, and its configuration.
 2. Invariants:
    - Only src/app/ and src/main.go may import this root package (L-01, X-05).
    - Zero inline comments below this header.
*/
package centralizedobservability

import (
	"context"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type Config = contracts.Config

type ObsAppLookupBridge interface {
	ApplicationExists(ctx context.Context, tenantID, appID string) (bool, error)
}

type DockerMetricPoint struct {
	Timestamp time.Time
	Value     float64
}

type DockerMetricSeries struct {
	Name   string
	Unit   string
	Points []DockerMetricPoint
}

type DockerHostMetricsBridge interface {
	GetDockerHostStats(ctx context.Context, tenantID, hostID string) ([]DockerMetricSeries, error)
}
