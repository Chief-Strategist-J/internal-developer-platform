/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DOCKERFILE DISCOVERY TESTS (V.3, SCI-DOCKERFILES)

 1. Role:
    - Verifies the tree filter that lists Dockerfile, Dockerfile.* and *.Dockerfile paths with their build context, and the ref validation of the query.
 2. Invariants:
    - Pure deterministic assertions; zero network or DB dependencies. Zero inline comments below this header.
*/
package tests

import (
	"errors"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
)

const (
	dockerfileTenantA = "tenant-a"
	dockerfileTenantB = "tenant-b"
	dockerfileRepoID  = "repo-1"
)

func TestSCIDockerfilesFilterSCIDockerfiles(t *testing.T) {
	paths := []string{"README.md", "Dockerfile", "svc/api/Dockerfile.prod", "svc/web/web.Dockerfile", "docs/Dockerfiles.md", "src/dockerfile"}
	got := rules.FilterDockerfiles(paths, "Orders_Repo")
	want := []contracts.DockerfileEntry{
		{Path: "Dockerfile", FileName: "Dockerfile", ContextDir: contracts.DockerfileRootDir, SuggestedServiceName: "orders-repo"},
		{Path: "svc/api/Dockerfile.prod", FileName: "Dockerfile.prod", ContextDir: "svc/api", SuggestedServiceName: "api"},
		{Path: "svc/web/web.Dockerfile", FileName: "web.Dockerfile", ContextDir: "svc/web", SuggestedServiceName: "web"},
	}
	if len(got) != len(want) {
		t.Fatalf("entries = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestSCIDockerfilesQueryNormalizeSCIDockerfiles(t *testing.T) {
	cases := []struct {
		name    string
		query   contracts.DockerfileQuery
		invalid bool
	}{
		{"default branch for tenant a", contracts.DockerfileQuery{TenantID: dockerfileTenantA, RepositoryID: dockerfileRepoID}, false},
		{"branch ref for tenant b", contracts.DockerfileQuery{TenantID: dockerfileTenantB, RepositoryID: dockerfileRepoID, Ref: "feat/x"}, false},
		{"traversal ref", contracts.DockerfileQuery{TenantID: dockerfileTenantA, RepositoryID: dockerfileRepoID, Ref: "a..b"}, true},
		{"missing tenant", contracts.DockerfileQuery{RepositoryID: dockerfileRepoID}, true},
	}
	for _, c := range cases {
		err := c.query.Normalize()
		if c.invalid != errors.Is(err, contracts.ErrInvalid) {
			t.Errorf("%s: err = %v, invalid want %v", c.name, err, c.invalid)
		}
	}
}
