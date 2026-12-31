/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD PUBLIC SURFACE (V.3 role 13, X-05)

 1. Public Surface:
    - Exposes the typed inputs and bridge interfaces the composition root implements for platform builds (server and ci) without importing this feature's internals.
 2. Invariants:
    - Only src/app wires implementations; this feature never imports source-control-integration or image-security.
    - Zero inline comments below this header.
*/
package deploymentorchestrator

import (
	"context"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
)

var ErrBuildTransient = contracts.ErrBuildTransient

func ValidImageRepository(repository string) bool { return rules.ValidImageRepository(repository) }

type (
	BuildInput  = contracts.BuildInput
	BuiltImage  = contracts.BuiltImage
	NodeImage   = contracts.NodeImage
	CIRunRef    = contracts.CIRunRef
	BuildOutput = contracts.BuiltImage

	GateAssessment = contracts.GateAssessment
	GateFinding    = contracts.GateFinding
)

const (
	CIStateRunning   = contracts.CIStateRunning
	CIStateSucceeded = contracts.CIStateSucceeded
	CIStateFailed    = contracts.CIStateFailed
)

type ImageBuilderBridge interface {
	FetchSource(ctx context.Context, in BuildInput) (string, error)
	Build(ctx context.Context, in BuildInput, workDir string) (BuiltImage, string, error)
	Import(ctx context.Context, img BuiltImage) (BuiltImage, error)
	Cleanup(ctx context.Context, workDir string, img BuiltImage, dropImage bool)
}

type CIBuildBridge interface {
	Dispatch(ctx context.Context, in BuildInput) error
	FindRun(ctx context.Context, in BuildInput) (CIRunRef, bool, error)
	ReadImage(ctx context.Context, in BuildInput, runID string) (BuiltImage, error)
}

type BuildEntitlementBridge interface {
	Allow(ctx context.Context, tenantID string, mode string) (bool, error)
}

type ImageGateBridge interface {
	Assess(ctx context.Context, tenantID, namespace string, img BuiltImage) (GateAssessment, error)
}
