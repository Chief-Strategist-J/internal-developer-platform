/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ORCHESTRATOR BUILD IMAGE GATE BRIDGE (X-03, SV-17, I-04)

 1. Role:
    - Adapts the image-security admission assessment (by repository and digest) to the deployment-orchestrator build image gate stage.
 2. Invariants:
    - Fail-closed: a nil security bridge, provider error or kill switch yields not admitted; the orchestrator also refuses to build when no gate is wired.
    - The assessment runs against the run's target namespace, which the image security admission requires; the deploy pipeline re-assesses before rollout.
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

func (g *OrchestratorImageGate) Assess(ctx context.Context, tenantID, namespace string, img deploymentorchestrator.BuiltImage) (deploymentorchestrator.GateAssessment, error) {
	if g == nil || g.Security == nil {
		return deploymentorchestrator.GateAssessment{}, errImageGateUnavailable
	}
	res, err := g.Security.AssessWorkloadImage(ctx, deploymentorchestrator.SecurityGateRequest{
		TenantID: tenantID, Namespace: namespace, ImageRepository: img.Repository, ImageDigest: img.Digest,
	})
	return deploymentorchestrator.GateAssessment{
		Admitted: res.Admitted && err == nil, Status: res.ScanStatus, BlockReason: res.BlockReason,
		Violations: res.Violations, Findings: gateFindings(res.Findings),
	}, err
}

func gateFindings(in []deploymentorchestrator.SecurityGateFinding) []deploymentorchestrator.GateFinding {
	out := make([]deploymentorchestrator.GateFinding, 0, len(in))
	for _, f := range in {
		out = append(out, deploymentorchestrator.GateFinding(f))
	}
	return out
}
