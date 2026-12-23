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

func TestBuildWorkloadDeployment_RegistryPortIsNotATag(t *testing.T) {
	cases := map[string]string{
		"host:5000/app":    "host:5000/app@sha256:aa",
		"host:5000/app:v1": "host:5000/app:v1",
		"app:v1":           "app:v1",
		"ghcr.io/org/app":  "ghcr.io/org/app@sha256:aa",
	}
	for repository, want := range cases {
		dep := buildWorkloadDeployment(contracts.DeployRequest{ServiceName: "svc", ImageRepository: repository, ImageDigest: "sha256:aa"}, nil)
		if got := dep.Spec.Template.Spec.Containers[0].Image; got != want {
			t.Fatalf("%s: image %s want %s", repository, got, want)
		}
	}
}
