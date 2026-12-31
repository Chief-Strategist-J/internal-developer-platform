/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD PORTS (V.3 role 08, SV-17, O-99)

 1. Role:
    - Ports for platform builds: entitlement, source fetch plus image build, CI build, image gate and the durable build queue and ledger.
 2. Invariants:
    - Implementations live behind src/app bridges or infra clients; this feature never imports another feature.
    - All execution of repository code stays behind ImageBuilderPort so an isolated worker can replace the host adapter.
    - Zero inline comments below this header.
*/
package ports

import (
	"context"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

type BuildEntitlementPort interface {
	Allow(ctx context.Context, tenantID string, mode string) (bool, error)
}

type ImageBuilderPort interface {
	FetchSource(ctx context.Context, in contracts.BuildInput) (string, error)
	Build(ctx context.Context, in contracts.BuildInput, workDir string) (contracts.BuiltImage, string, error)
	Import(ctx context.Context, img contracts.BuiltImage) (contracts.BuiltImage, error)
	Cleanup(ctx context.Context, workDir string, img contracts.BuiltImage, dropImage bool)
}

type ImageStorePort interface {
	Present(ctx context.Context, images []contracts.NodeImage) ([]contracts.NodeImage, error)
	Delete(ctx context.Context, img contracts.NodeImage, tag string) error
}

type WorkloadTeardownPort interface {
	TeardownWorkload(ctx context.Context, tenantID, namespace, name string) error
}

type CIBuildPort interface {
	Dispatch(ctx context.Context, in contracts.BuildInput) error
	FindRun(ctx context.Context, in contracts.BuildInput) (contracts.CIRunRef, bool, error)
	ReadImage(ctx context.Context, in contracts.BuildInput, runID string) (contracts.BuiltImage, error)
}

type ImageGatePort interface {
	Assess(ctx context.Context, tenantID, namespace string, img contracts.BuiltImage) (contracts.GateAssessment, error)
}

type BuildSettingsPort interface {
	GetBuildSettings(ctx context.Context, tenantID string) (contracts.TenantBuildSettings, bool, error)
	SaveBuildSettings(ctx context.Context, s contracts.TenantBuildSettings) error
}

type BuildQueuePort interface {
	ListRunsAwaitingBuild(ctx context.Context, reclaimBefore time.Time, limit int) ([]contracts.DeploymentRun, error)
	ClaimBuild(ctx context.Context, tenantID string, runID string, now time.Time, reclaimBefore time.Time) (bool, error)
	SaveBuildResult(ctx context.Context, run contracts.DeploymentRun, event contracts.OutboxEventRecord) error
	SaveBuildProgress(ctx context.Context, run contracts.DeploymentRun, renewedAt time.Time) error
}

type BuildReleasePort interface {
	ReleaseBuild(ctx context.Context, tenantID string, runID string, claimedAt time.Time, releaseTo time.Time) error
}
