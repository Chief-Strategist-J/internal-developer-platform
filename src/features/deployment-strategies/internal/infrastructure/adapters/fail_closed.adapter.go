/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FAIL-CLOSED UNAVAILABLE ADAPTERS (I-06, I-47, P0-03, P0-04)

 1. Purpose:
    - Explicit fail-closed adapters wired in production only if downstream endpoints or cluster clients fail initialization.
    - Prevents falling back to fake/sandbox success responses in production environments.
 2. Invariants:
    - Always rejects operations with typed DownstreamUnavailableError; zero inline comments below header.
*/

package adapters

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/features/deployment-strategies/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

type FailClosedDeliveryAdapter struct {
	reason string
}

func NewFailClosedDeliveryAdapter(reason string) *FailClosedDeliveryAdapter {
	return &FailClosedDeliveryAdapter{reason: reason}
}

func (a *FailClosedDeliveryAdapter) CheckMeshHealth(_ context.Context, _, _ string) error {
	return instrument.FromExternal(errors.NewConflictError(a.reason))
}

func (a *FailClosedDeliveryAdapter) SetTrafficWeight(_ context.Context, _, _ string, _ int) error {
	return instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) GetTrafficWeight(_ context.Context, _, _ string) (int, error) {
	return 0, instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) SetDestinationWeights(_ context.Context, _ ports.RolloutTarget, _ []contracts.WeightedDestination) error {
	return instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) GetDestinationWeights(_ context.Context, _ ports.RolloutTarget) ([]contracts.WeightedDestination, error) {
	return nil, instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) GetCanaryHealth(_ context.Context, _, _ string) (contracts.PodHealthReport, error) {
	return contracts.PodHealthReport{}, instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) ScaleCanaryReplicas(_ context.Context, _, _ string, _ int) error {
	return instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) PromoteStableRevision(_ context.Context, _, _, _ string) error {
	return instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}

func (a *FailClosedDeliveryAdapter) QueryMetricSamples(_ context.Context, _, _, _ string, _ time.Duration) ([]float64, error) {
	return nil, instrument.FromExternal(errors.NewDownstreamUnavailableError(a.reason))
}
