package adapters

import (
	"testing"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

func TestWorkloadSettingsHardenOnlyDirectDeploys(t *testing.T) {
	settings := contracts.WorkloadSettings{CPURequest: "100m", RunAsNonRoot: true, DropAllCapabilities: true}
	for name, runtime := range map[string]*contracts.RuntimeSpec{"direct": nil, "application": {}} {
		req := contracts.DeployRequest{ServiceName: "svc", Runtime: runtime}
		dep := buildWorkloadDeployment(req, nil)
		applyWorkloadSettings(&dep.Spec, req, settings)
		c := dep.Spec.Template.Spec.Containers[0]
		if *c.SecurityContext.AllowPrivilegeEscalation || c.Resources.Requests.Cpu().String() != "100m" || c.Resources.Limits != nil {
			t.Fatalf("%s: unexpected container %+v", name, c)
		}
		if hardened := c.SecurityContext.RunAsNonRoot != nil && c.SecurityContext.Capabilities != nil; hardened != (runtime == nil) {
			t.Fatalf("%s: hardened = %v", name, hardened)
		}
	}
}
