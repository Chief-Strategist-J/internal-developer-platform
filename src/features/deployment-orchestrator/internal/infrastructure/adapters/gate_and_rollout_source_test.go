package adapters

import (
	"testing"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
)

func TestBuildWorkloadDeployment_RecordsSourceOnTheWorkload(t *testing.T) {
	dep := buildWorkloadDeployment(contracts.DeployRequest{ServiceName: "svc", Namespace: "dev", RepositoryID: "scr_1", Ref: "main", CommitSHA: "abc"}, nil)
	for _, got := range []map[string]string{dep.Annotations, dep.Spec.Template.Annotations} {
		if got["idp.platform/repository-id"] != "scr_1" || got["idp.platform/ref"] != "main" || got["idp.platform/commit-sha"] != "abc" {
			t.Fatalf("source annotations missing: %v", got)
		}
	}
	if bare := buildWorkloadDeployment(contracts.DeployRequest{ServiceName: "svc"}, nil); len(bare.Annotations) != 0 {
		t.Fatalf("empty source must not annotate: %v", bare.Annotations)
	}
}
