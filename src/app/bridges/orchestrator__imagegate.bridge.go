/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR BUILD IMAGE GATE BRIDGE (X-03, SV-17, I-04)

 1. Role:
    - Adapts the image-security admission assessment (by repository and digest) to the deployment-orchestrator build image gate stage.
 2. Invariants:
    - Fail-closed: a nil security bridge, provider error or kill switch yields not admitted; the orchestrator also refuses to build when no gate is wired.
    - The build stage has no target namespace, so the assessment runs with an empty namespace; the deploy pipeline re-assesses with the real namespace.
    - Zero inline comments below this header.
*/
package bridges

import (
	"context"
	"errors"

	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
)

var errImageGateUnavailable = errors.New("image security gate is unavailable")

type OrchestratorImageGate struct {
	Security *OrchestratorImageSecurityBridge
}

func NewOrchestratorImageGate(security *OrchestratorImageSecurityBridge) *OrchestratorImageGate {
	return &OrchestratorImageGate{Security: security}
}

func (g *OrchestratorImageGate) Assess(ctx context.Context, tenantID string, img deploymentorchestrator.BuiltImage) (bool, string, error) {
	if g == nil || g.Security == nil {
		return false, "", errImageGateUnavailable
	}
	res, err := g.Security.AssessWorkloadImage(ctx, deploymentorchestrator.SecurityGateRequest{
		TenantID: tenantID, ImageRepository: img.Repository, ImageDigest: img.Digest,
	})
	return res.Admitted && err == nil, res.ScanStatus, err
}
