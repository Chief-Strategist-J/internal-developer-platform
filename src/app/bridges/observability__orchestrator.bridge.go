/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OBSERVABILITY <-> DEPLOYMENT ORCHESTRATOR BRIDGE (X-03)

 1. Role:
    - Gives observability what another feature owns, in observability's own types.
 2. Invariants:
    - The other module is resolved on each call because it is built later.
    - Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"time"

	observability "internal-developer-platform/src/features/centralized-observability"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
)

const (
	obsChangesBridgeID = "centralized-observability-deployment-orchestrator"
	obsChangesPage     = 200
	obsChangeKind      = "deployment"
)

type ObservabilityChangeBridge struct {
	orchestrator func() *deploymentorchestrator.DeploymentOrchestratorModule
	hopTimeout   time.Duration
}

func NewObservabilityChangeBridge(orchestrator func() *deploymentorchestrator.DeploymentOrchestratorModule, hopTimeout time.Duration) *ObservabilityChangeBridge {
	return &ObservabilityChangeBridge{orchestrator: orchestrator, hopTimeout: hopTimeout}
}

func (b *ObservabilityChangeBridge) Changes(ctx context.Context, tenantID, serviceName string, from, to time.Time) ([]observability.Change, error) {
	return runBridgeCall(ctx, bridgeCallSpec{
		spanName: "bridge.observability_changes.list", integrationID: obsChangesBridgeID,
		operation: "list_changes", hopTimeout: b.hopTimeout,
		providerNil: b.orchestrator() == nil, providerName: "deployment orchestrator",
	}, []observability.Change(nil), func(callCtx context.Context) ([]observability.Change, error) {
		out := []observability.Change{}
		// shortcut: reads all of the tenant's runs a page at a time; add a query by service and time when a tenant has thousands.
		for after := ""; ; {
			runs, err := b.orchestrator().Runs(callCtx, tenantID, after, obsChangesPage)
			if err != nil {
				return nil, err
			}
			for _, run := range runs {
				after = run.ID
				if run.ServiceName == serviceName && !run.CreatedAt.Before(from) && !run.CreatedAt.After(to) {
					out = append(out, observability.Change{Kind: obsChangeKind, Summary: run.ServiceName + " deployed to " + run.Environment + " " + run.ImageDigest, OccurredAt: run.CreatedAt})
				}
			}
			if len(runs) < obsChangesPage {
				return out, nil
			}
		}
	})
}
