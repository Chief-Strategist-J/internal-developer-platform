/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT STRATEGIES INDEX (V.3 role 13, X-05)

1. Role:
   - Public feature entrypoint exporting Module constructor and types only.
2. Invariants:
   - Zero internal domain services, ports, or adapters exported outside the feature.
   - Zero inline comments below header.
*/

package deploymentstrategies

import "context"

type DRGuardBridge interface {
	IsWorkloadFenced(ctx context.Context, tenantID, workloadID string) (bool, error)
}

type DeployRun struct {
	RunID           string
	ServiceName     string
	Environment     string
	Namespace       string
	ImageRepository string
	ImageDigest     string
	CommitSHA       string
	Status          string
}

type DeployRunBridge interface {
	GetRun(ctx context.Context, tenantID, runID string) (DeployRun, bool, error)
}

type PlanSummary struct {
	ID           string
	Name         string
	StrategyType string
	Strategy     string
	Replicas     int
}

type PlanLookupProvider interface {
	GetPlanSummary(ctx context.Context, tenantID, planID string) (PlanSummary, bool, error)
}

type AppDirectory interface {
	AppExists(ctx context.Context, tenantID, appID string) (bool, error)
}

type RolloutHostProvider interface {
	HostOwnedByRollout(ctx context.Context, tenantID, namespace, host string) (bool, error)
}

type StrategiesBridgeProvider interface {
	CheckRolloutPlanExists(ctx context.Context, tenantID, planID string) (bool, error)
}

func NewModule(deps ModuleDeps) *DeploymentStrategiesModule {
	return BuildModule(deps)
}
