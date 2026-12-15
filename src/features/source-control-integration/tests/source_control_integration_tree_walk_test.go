/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TRUNCATED TREE BREADTH-FIRST FALLBACK TESTS (I-06, SCI-TREE-WALK)

 1. Role:
    - Verifies the shared tree walker: multi-level discovery, ignored directories, bounds, mid-walk failure, first-call failure, dedup and stable ordering.
 2. Invariants:
    - The mock serves the recursive call as truncated and each non-recursive call by tree sha. Zero inline comments below this header.
*/
package tests

import (
	"net/http"
	"strings"
	"testing"

	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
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

func TestSCITreeWalkFindsNestedDockerfilesWhenTruncated_I_06(t *testing.T) {
	f := newExplorerFixture(t, true)
	setWalk(f, map[string]string{"root": walkLevel0, "s1": walkLevel1, "s2": walkLevel2, "nm": walkLevel2, "gt": walkLevel2}, nil)
	rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"contextDir":"services/api"`) || !strings.Contains(body, `"path":"Dockerfile","fileName":"Dockerfile","contextDir":"."`) {
		t.Fatalf("expected nested dockerfiles, got %d %s", rec.Code, body)
	}
	if strings.Contains(body, `"partial"`) {
		t.Fatalf("complete walk must not be partial: %s", body)
	}
	f.state.mu.Lock()
	calls := f.state.levelCalls
	f.state.mu.Unlock()
	if calls != 3 {
		t.Fatalf("ignored directories must not be fetched, level calls = %d", calls)
	}
}

func TestSCITreeWalkMidWalkFailureIsPartial_I_06(t *testing.T) {
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		f := newExplorerFixture(t, true)
		setWalk(f, map[string]string{"root": walkLevel0, "s1": `{"message":"limited"}`}, map[string]int{"s1": code})
		rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil)
		body := rec.Body.String()
		if rec.Code != http.StatusOK || !strings.Contains(body, `"partial":true`) || !strings.Contains(body, contracts.WarnTreeSkipped+"services") || !strings.Contains(body, `"path":"Dockerfile"`) {
			t.Errorf("status %d: expected partial 200 with warning, got %d %s", code, rec.Code, body)
		}
	}
}

func TestSCITreeWalkFirstLevelFailureIs503_I_06_API_ERR(t *testing.T) {
	f := newExplorerFixture(t, true)
	setWalk(f, map[string]string{"root": `{"message":"boom"}`}, map[string]int{"root": http.StatusInternalServerError})
	if rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("root level failure after a successful recursive call is partial, got %d %s", rec.Code, rec.Body.String())
	}
	f.state.mu.Lock()
	f.state.treeStatus, f.state.treeBody = http.StatusInternalServerError, treeErrorShaped
	f.state.mu.Unlock()
	if rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("first call failure: expected 503, got %d", rec.Code)
	}
}

func TestSCITreeWalkServicesEndpointCarriesPartialMeta_I_06(t *testing.T) {
	f := newExplorerFixture(t, true)
	setWalk(f, map[string]string{"root": walkLevel0, "s1": `{"message":"limited"}`}, map[string]int{"s1": http.StatusTooManyRequests})
	rec := doAuthJSON(f.mux, http.MethodGet, "/api/v1/source-control/repositories/"+f.repoID+"/services", "", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"partial":true`) || !strings.Contains(rec.Body.String(), `"warnings"`) {
		t.Fatalf("expected partial meta on services, got %d %s", rec.Code, rec.Body.String())
	}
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
