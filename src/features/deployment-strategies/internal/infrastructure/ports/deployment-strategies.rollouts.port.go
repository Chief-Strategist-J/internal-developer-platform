package ports

import (
	"context"

	contracts "internal-developer-platform/src/features/deployment-strategies/internal/contracts"
)

type RolloutKey struct {
	TenantID  string
	AppID     string
	RolloutID string
}

type RolloutTarget struct {
	TenantID   string
	ClusterID  string
	Namespace  string
	WorkloadID string
}

type RolloutPage struct {
	Limit  int
	Cursor string
}

type SubsetTrafficPort interface {
	SetDestinationWeights(ctx context.Context, target RolloutTarget, destinations []contracts.WeightedDestination) error
	GetDestinationWeights(ctx context.Context, target RolloutTarget) ([]contracts.WeightedDestination, error)
}

type AppRolloutRepositoryPort interface {
	GetAppRollout(ctx context.Context, key RolloutKey) (contracts.RolloutView, error)
	ListAppRollouts(ctx context.Context, key RolloutKey, page RolloutPage) ([]contracts.RolloutView, error)
	ListRolloutMetrics(ctx context.Context, key RolloutKey, page RolloutPage) ([]contracts.RolloutMetric, error)
	HostOwnedByRollout(ctx context.Context, target RolloutTarget) (bool, error)
	ListRolloutEvents(ctx context.Context, key RolloutKey, page RolloutPage) ([]contracts.RolloutEvent, error)
}
