package ports

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

type FlowSource interface {
	// Flows returns up to limit of the newest network flows seen by the relay at endpoint.
	Flows(ctx context.Context, endpoint contracts.SourceEndpoint, limit int) ([]contracts.NetworkFlow, error)
}
