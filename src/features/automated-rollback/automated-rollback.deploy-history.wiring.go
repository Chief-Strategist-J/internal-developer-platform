/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK DEPLOY HISTORY WIRING (V.3 role 15, X-03)

1. Purpose:
   - Adapts the root-level DeployHistoryBridge (primitive types) to the feature-owned DeployHistoryPort.
2. Invariants:
   - A nil bridge yields a nil port so the service fails closed (503) when deployRunId is used.
   - Zero inline comments below this header.
*/

package automatedrollback

import (
	"context"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
)

type deployHistoryPort struct {
	bridge DeployHistoryBridge
}

func newDeployHistoryPort(bridge DeployHistoryBridge) ports.DeployHistoryPort {
	if bridge == nil {
		return nil
	}
	return &deployHistoryPort{bridge: bridge}
}

func toRunRef(run DeployRun) contracts.DeployRunRef {
	return contracts.DeployRunRef{
		RunID: run.RunID, ServiceName: run.ServiceName, Environment: run.Environment,
		ImageRepository: run.ImageRepository, ImageDigest: run.ImageDigest, CommitSHA: run.CommitSHA, Ref: run.Ref,
	}
}

func (p *deployHistoryPort) GetRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error) {
	run, found, err := p.bridge.GetRun(ctx, tenantID, runID)
	return toRunRef(run), found, err
}

func (p *deployHistoryPort) PreviousGoodRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error) {
	run, found, err := p.bridge.PreviousGoodRun(ctx, tenantID, runID)
	return toRunRef(run), found, err
}
