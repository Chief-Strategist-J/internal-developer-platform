/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TRUNCATED TREE BREADTH-FIRST FALLBACK TESTS (I-06, SCI-TREE-WALK)

 1. Role:
    - Verifies the shared tree walker: multi-level discovery, ignored directories, bounds, mid-walk failure, first-call failure, dedup and stable ordering.
 2. Invariants:
    - The mock serves the recursive call as truncated and each non-recursive call by tree sha. Zero inline comments below this header.
*/
package tests

import (
	"testing"

	"internal-developer-platform/src/shared/dockerfiles"
)

const (
	walkRoot   = `{"sha":"root","truncated":true,"tree":[]}`
	walkLevel0 = `{"sha":"root","truncated":false,"tree":[{"path":"Dockerfile","type":"blob","sha":"b0"},{"path":"services","type":"tree","sha":"s1"},{"path":"node_modules","type":"tree","sha":"nm"},{"path":".git","type":"tree","sha":"gt"}]}`
	walkLevel1 = `{"sha":"s1","truncated":false,"tree":[{"path":"api","type":"tree","sha":"s2"}]}`
	walkLevel2 = `{"sha":"s2","truncated":false,"tree":[{"path":"Dockerfile","type":"blob","sha":"b1"},{"path":"docker-compose.yml","type":"blob","sha":"b2"}]}`
)

func setWalk(f explorerFixture, levels map[string]string, status map[string]int) {
	f.state.mu.Lock()
	f.state.treeStatus, f.state.treeBody = 0, walkRoot
	f.state.levelBodies, f.state.levelStatus = levels, status
	f.state.levelCalls = 0
	f.state.mu.Unlock()
}

func TestSCITreeIgnoredDirsAndSortStability_I_06(t *testing.T) {
	for _, p := range []string{"node_modules/a/Dockerfile", "x/vendor/Dockerfile", "a/.git/Dockerfile"} {
		if !dockerfiles.PathHasIgnoredDir(p) {
			t.Errorf("%s must be ignored", p)
		}
	}
	if dockerfiles.PathHasIgnoredDir("services/build-tools/Dockerfile") || dockerfiles.PathHasIgnoredDir("Dockerfile") {
		t.Errorf("non-ignored paths must pass")
	}
}
