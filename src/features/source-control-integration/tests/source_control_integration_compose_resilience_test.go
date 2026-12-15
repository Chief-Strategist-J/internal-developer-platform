/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMPOSE RESILIENCE TESTS (SCI-SERVICES, I-06)

 1. Role:
    - Verifies per-service compose decoding, bounded unparsed-service warnings, the dropped-file count, partial discovery metadata on read failures, the tree listing cache and the shared path validator.
 2. Invariants:
    - One undecodable service never fails the whole file; failures and skipped files always surface as partial metadata. Ephemeral servers only. Zero inline comments below this header.
*/
package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/dockerfiles"
)

const resilienceEnvPort = "services:\n  web:\n    image: nginx\n    ports:\n      - target: ${PORT}\n  api:\n    image: api:1\n    ports: [\"8080:80\"]\n"

func TestSCIComposeParserKeepsGoodServicesWhenOneIsUndecodable_SCI_SERVICES(t *testing.T) {
	cases := []struct {
		name         string
		raw          string
		wantServices []string
		wantWarnings int
	}{
		{"env var in port target", resilienceEnvPort, []string{"api"}, 1},
		{"all good", "services:\n  a:\n    image: x\n  b:\n    image: y\n", []string{"a", "b"}, 0},
		{"mixed good and bad", "services:\n  a:\n    image: x\n  bad:\n    ports: [{target: [1]}]\n  c:\n    image: z\n", []string{"a", "c"}, 1},
		{"all bad", "services:\n  x:\n    ports: [{target: [1]}]\n  y:\n    ports: [{target: {k: v}}]\n", []string{}, 2},
	}
	for _, c := range cases {
		file := rules.ParseComposeFile("docker-compose.yml", []byte(c.raw), false)
		names := []string{}
		for _, s := range file.Services {
			names = append(names, s.Name)
		}
		unparsed := 0
		for _, w := range file.Warnings {
			if strings.HasPrefix(w, contracts.WarnServiceUnparsed) {
				unparsed++
			}
		}
		if file.ParseError != "" || strings.Join(names, ",") != strings.Join(c.wantServices, ",") || unparsed != c.wantWarnings {
			t.Errorf("%s: services=%v warnings=%v parseError=%q", c.name, names, file.Warnings, file.ParseError)
		}
	}
}

func TestSCIComposeParserBoundsUnparsedServiceWarnings_SCI_SERVICES(t *testing.T) {
	var raw strings.Builder
	raw.WriteString("services:\n")
	for i := 0; i < contracts.ComposeMaxServiceWarnings+5; i++ {
		fmt.Fprintf(&raw, "  s%02d:\n    ports: [{target: [1]}]\n", i)
	}
	file := rules.ParseComposeFile("docker-compose.yml", []byte(raw.String()), false)
	if len(file.Warnings) != contracts.ComposeMaxServiceWarnings || len(file.Services) != 0 {
		t.Fatalf("warnings=%d services=%d, want %d warnings and none parsed", len(file.Warnings), len(file.Services), contracts.ComposeMaxServiceWarnings)
	}
}

func TestSCIFilterComposeFilesReportsDroppedOverrides_SCI_SERVICES(t *testing.T) {
	paths := []string{"docker-compose.yml"}
	for i := 0; i < contracts.MaxComposeFiles+4; i++ {
		paths = append(paths, fmt.Sprintf("svc%02d/docker-compose.override.yml", i))
	}
	kept, dropped := rules.FilterComposeFiles(paths, contracts.MaxComposeFiles)
	if len(kept) != contracts.MaxComposeFiles || dropped != 5 || kept[0] != "docker-compose.yml" {
		t.Fatalf("kept=%d dropped=%d first=%s", len(kept), dropped, kept[0])
	}
	if kept, dropped = rules.FilterComposeFiles(paths[:3], contracts.MaxComposeFiles); len(kept) != 3 || dropped != 0 {
		t.Fatalf("under limit: kept=%d dropped=%d", len(kept), dropped)
	}
}

func TestSCIServicesEndpointReadFailureIsPartial_I_06(t *testing.T) {
	f := newExplorerFixture(t, true)
	setTree(f, 0, servicesTree)
	setContents(f, http.StatusInternalServerError, `{"message":"boom"}`)
	rec := doAuthJSON(f.mux, http.MethodGet, servicesURL(f.repoID, ""), "", "", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"partial":true`) || !strings.Contains(body, contracts.WarnComposeReadFailed) {
		t.Fatalf("expected partial meta with read warning, got %d %s", rec.Code, body)
	}
}

func TestSCITreeListingIsCachedPerRefAndTenant_I_06(t *testing.T) {
	f := newExplorerFixture(t, true)
	setTree(f, 0, treeOKBody)
	url := dockerfilesURL(f.repoID, "?ref="+testCommitSHA)
	first := doAuthJSON(f.mux, http.MethodGet, url, "", "", nil).Body.String()
	setTree(f, 0, `{"sha":"t2","truncated":false,"tree":[{"path":"README.md","type":"blob"}]}`)
	second := doAuthJSON(f.mux, http.MethodGet, url, "", "", nil).Body.String()
	other := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, "?ref=other-branch"), "", "", nil).Body.String()
	if !strings.Contains(second, `"path":"svc/api/Dockerfile.prod"`) || !strings.Contains(first, `"path":"Dockerfile"`) {
		t.Fatalf("same sha ref must hit the cache: first=%s second=%s", first, second)
	}
	if strings.Contains(other, `"path":"Dockerfile"`) {
		t.Fatalf("a different ref must not reuse the cached listing: %s", other)
	}
	foreign := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, f.cfg), middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: otherTenantID, allowExec: true}), nil).RegisterRoutes(foreign)
	if rec := doAuthJSON(foreign, http.MethodGet, url, "", "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("tenant-b must not read tenant-a cached listing: got %d", rec.Code)
	}
}

func TestSCISharedDockerfilePathRulesAreStrict_SCI_SERVICES(t *testing.T) {
	cases := map[string]bool{
		"Dockerfile": true, "svc/api/Dockerfile.prod": true, ".": true, "": false, "/abs/Dockerfile": false,
		"a//b/Dockerfile": false, "../x/Dockerfile": false, "a/../b": false, "a\\b": false, "a\x00b": false,
	}
	for p, want := range cases {
		if got := dockerfiles.ValidRelativePath(p, contracts.DockerfileFieldMaxLen); got != want {
			t.Errorf("ValidRelativePath(%q) = %v, want %v", p, got, want)
		}
		if got := contracts.ValidRepoRelativePath(p); got != want {
			t.Errorf("contracts.ValidRepoRelativePath(%q) = %v, want %v", p, got, want)
		}
	}
	if dockerfiles.ValidRelativePath(strings.Repeat("a", contracts.DockerfileFieldMaxLen+1), contracts.DockerfileFieldMaxLen) {
		t.Error("over-long path accepted")
	}
}

func TestSCISharedDockerfileNameAndIgnoreList_SCI_SERVICES(t *testing.T) {
	for name, want := range map[string]bool{"Dockerfile": true, "Dockerfile.prod": true, "api.Dockerfile": true, "dockerfile": false, "Dockerfile2": false} {
		if got := dockerfiles.IsDockerfileName(name); got != want {
			t.Errorf("IsDockerfileName(%q) = %v, want %v", name, got, want)
		}
	}
	if !dockerfiles.IgnoredDir("node_modules") || dockerfiles.IgnoredDir("src") || !dockerfiles.PathHasIgnoredDir("a/vendor/Dockerfile") || dockerfiles.PathHasIgnoredDir("vendor") {
		t.Error("ignore list mismatch")
	}
}
