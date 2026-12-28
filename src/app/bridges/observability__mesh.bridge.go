/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY TO MESH PLATFORM LIMITS BRIDGE (X-03)

  - Field mapping only; mesh is built later, so the provider is resolved per call and a missing one fails closed.
*/
package bridges

import (
	"context"
	"time"

	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	"internal-developer-platform/src/features/mesh"
	appErrors "internal-developer-platform/src/shared/errors"
)

func NewObservabilityMeshLimits(provider func() *mesh.MeshModule) func(context.Context) (centralizedobservability.MeshLimits, error) {
	return func(ctx context.Context) (centralizedobservability.MeshLimits, error) {
		module := provider()
		if module == nil {
			return centralizedobservability.MeshLimits{}, appErrors.NewConflictError("mesh platform limits are not available")
		}
		sample, window, items, err := module.PlatformLimits(ctx)
		if err != nil {
			return centralizedobservability.MeshLimits{}, err
		}
		return centralizedobservability.MeshLimits{
			MaxWindow: time.Duration(window) * time.Second, SampleWindow: time.Duration(sample) * time.Second, MaxItems: items,
		}, nil
	}
}
