package ports

import (
	"context"
	"time"

	contracts "internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type MeshLimitsPort func(context.Context) (contracts.MeshLimits, error)

type MeshScope struct {
	MaxItems    int
	TenantID    string
	ClusterID   string
	Namespaces  []string
	ServiceName string
}

type MeshWindow struct {
	From time.Time
	To   time.Time
	Step time.Duration
	Rate time.Duration
}

type MeshMetricsPort interface {
	Series(ctx context.Context, scope MeshScope, window MeshWindow, signal string) ([]contracts.MeshSeries, error)
	Topology(ctx context.Context, scope MeshScope, window MeshWindow) (contracts.MeshTopologyView, error)
	ServiceVersions(ctx context.Context, scope MeshScope, window MeshWindow) ([]contracts.MeshServiceVersion, error)
}

type MeshTraceSearchPort interface {
	SearchTraces(ctx context.Context, scope MeshScope, window MeshWindow, limit int) ([]contracts.MeshTraceSummary, error)
}

type MeshClusterLookupPort interface {
	Namespaces(ctx context.Context, tenantID string, platform bool) ([]string, error)
}
