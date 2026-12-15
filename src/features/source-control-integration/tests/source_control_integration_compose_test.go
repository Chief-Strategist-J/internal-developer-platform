/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL COMPOSE AND SERVICES TESTS (V.3, SCI-SERVICES)

 1. Role:
    - Table tests for compose file detection, parsing, bounds, merge and dedup, plus the services endpoint over the GitHub mock.
 2. Invariants:
    - Ephemeral servers only; no env value or file body ever appears in responses. Zero inline comments below this header.
*/
package tests

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/features/source-control-integration/internal/contracts"
	"internal-developer-platform/src/features/source-control-integration/internal/domain/rules"
	"internal-developer-platform/src/infra/middleware"
)

const (
	composeSecret   = "compose-secret-value"
	composeMain     = "docker-compose.yml"
	composeOverride = "docker-compose.override.yml"
	composeYAML     = "x-common: &common\n  restart: always\nservices:\n  web:\n    <<: *common\n    build:\n      context: ./web\n      dockerfile: Dockerfile.prod\n      target: runtime\n    ports: [\"8080:80\", \"127.0.0.1:9000:9000/tcp\", {target: 443, published: \"8443\"}]\n    depends_on: {db: {condition: service_healthy}}\n    profiles: [dev]\n    environment:\n      TOKEN: " + composeSecret + "\n      MODE: prod\n    healthcheck: {test: [CMD, true]}\n  api:\n    build: ./api\n    depends_on: [db]\n    environment: [\"KEY=" + composeSecret + "\", BARE]\n    extends: {file: base.yml, service: x}\n  db:\n    image: postgres:16\n"
	composeEscape   = "services:\n  bad:\n    build: ../../outside\n  remote:\n    build: https://example.invalid/repo.git\n"
)

func TestSCIComposeFileKindSCIServices(t *testing.T) {
	cases := []struct {
		name     string
		compose  bool
		override bool
	}{
		{"docker-compose.yml", true, false}, {"docker-compose.yaml", true, false}, {"compose.yml", true, false}, {"compose.yaml", true, false},
		{"docker-compose.prod.yml", true, true}, {"compose.dev.yaml", true, true}, {"docker-compose.txt", false, false}, {"my-compose.yml", false, false}, {"compose..yml", false, false},
	}
	for _, c := range cases {
		if ok, ov := rules.ComposeFileKind(c.name); ok != c.compose || ov != c.override {
			t.Errorf("%s: got (%v,%v), want (%v,%v)", c.name, ok, ov, c.compose, c.override)
		}
	}
}

func TestSCIComposeParserSummarisesServicesWithoutValuesSCIServices(t *testing.T) {
	file := rules.ParseComposeFile("deploy/"+composeMain, []byte(composeYAML), false)
	if file.ParseError != "" || len(file.Services) != 3 {
		t.Fatalf("parse = %+v", file)
	}
	byName := map[string]contracts.ComposeService{}
	for _, s := range file.Services {
		byName[s.Name] = s
	}
	web := byName["web"]
	if web.ContextDir != "deploy/web" || web.DockerfilePath != "deploy/web/Dockerfile.prod" || web.Target != "runtime" || !web.HasBuild || !web.HasHealthcheck {
		t.Errorf("web = %+v", web)
	}
	if !reflect.DeepEqual(web.DependsOn, []string{"db"}) || !reflect.DeepEqual(web.Profiles, []string{"dev"}) || !reflect.DeepEqual(web.EnvNames, []string{"MODE", "TOKEN"}) || len(web.Ports) != 3 {
		t.Errorf("web details = %+v", web)
	}
	if api := byName["api"]; api.DockerfilePath != "deploy/api/Dockerfile" || !reflect.DeepEqual(api.Warnings, []string{contracts.WarnExtendsNotResolved}) || !reflect.DeepEqual(api.EnvNames, []string{"BARE", "KEY"}) {
		t.Errorf("api = %+v", api)
	}
	if db := byName["db"]; db.HasBuild || db.Image != "postgres:16" {
		t.Errorf("db = %+v", db)
	}
	if strings.Contains(strings.Join(web.EnvNames, ","), composeSecret) {
		t.Error("env value leaked")
	}
}

func TestSCIComposeParserRejectsEscapesAndBadYAMLSCIServices(t *testing.T) {
	escape := rules.ParseComposeFile(composeMain, []byte(composeEscape), false)
	for _, s := range escape.Services {
		if s.HasBuild {
			t.Errorf("service %s must not be buildable: %+v", s.Name, s)
		}
	}
	for _, raw := range []string{"services: [", fuzzCustomTag, fuzzAliasBomb + strings.Repeat("d: *a\n", contracts.ComposeMaxAliases+1)} {
		if f := rules.ParseComposeFile(composeMain, []byte(raw), false); f.ParseError != contracts.ComposeParseErrorMsg {
			t.Errorf("expected fixed parse error, got %+v", f)
		}
	}
}

func TestSCIServicesMergeDedupSCIServices(t *testing.T) {
	base := rules.ParseComposeFile(composeMain, []byte(composeYAML), false)
	override := rules.ParseComposeFile(composeOverride, []byte("services:\n  db:\n    ports: [\"5432:5432\"]\n  web:\n    profiles: [debug]\n"), false)
	dockerfiles := rules.FilterDockerfiles([]string{"web/Dockerfile.prod", "api/Dockerfile", "tools/seed/Dockerfile"}, "Orders")
	got := rules.MergeServices([]contracts.ComposeFile{base, override}, dockerfiles)
	names := []string{}
	for _, e := range got {
		names = append(names, e.Name+":"+e.Kind)
	}
	want := []string{"api:compose", "db:image", "seed:dockerfile", "web:compose"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("entries = %v, want %v", names, want)
	}
	if db := got[1]; !reflect.DeepEqual(db.Ports, []int{5432}) || db.IsOverride || db.Buildable || len(db.Warnings) == 0 {
		t.Errorf("db merge = %+v", db)
	}
	if web := got[3]; !reflect.DeepEqual(web.Profiles, []string{"debug", "dev"}) || web.DockerfilePath != "web/Dockerfile.prod" {
		t.Errorf("web merge = %+v", web)
	}
	if filtered := rules.FilterServices(got, " SEED "); len(filtered) != 1 || filtered[0].Name != "seed" {
		t.Errorf("filter = %+v", filtered)
	}
}

const (
	servicesPathFmt = "/api/v1/source-control/repositories/%s/services"
	servicesTree    = `{"sha":"t1","truncated":false,"tree":[{"path":"docker-compose.yml","type":"blob"},{"path":"web/Dockerfile.prod","type":"blob"},{"path":"tools/Dockerfile","type":"blob"}]}`
)

func servicesURL(repoID, query string) string {
	return strings.Replace(servicesPathFmt, "%s", repoID, 1) + query
}

func TestSCIServicesEndpointUnifiedListAndFilterSCI_SERVICES(t *testing.T) {
	f := newExplorerFixture(t, true)
	setTree(f, 0, servicesTree)
	setContents(f, 0, contentsBody(composeYAML))
	rec := doAuthJSON(f.mux, http.MethodGet, servicesURL(f.repoID, ""), "", "", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, composeSecret) || !strings.Contains(body, `"name":"web"`) || !strings.Contains(body, `"kind":"image"`) || !strings.Contains(body, `"kind":"dockerfile"`) {
		t.Fatalf("expected unified list, got %d %s", rec.Code, body)
	}
	filtered := doAuthJSON(f.mux, http.MethodGet, servicesURL(f.repoID, "?q=POSTGRES"), "", "", nil).Body.String()
	if !strings.Contains(filtered, `"name":"db"`) || strings.Contains(filtered, `"name":"web"`) {
		t.Fatalf("q filter failed: %s", filtered)
	}
}

func TestSCIServicesEndpointErrorsAndAuthSCI_TS_EC_04(t *testing.T) {
	f := newExplorerFixture(t, true)
	setTree(f, 0, servicesTree)
	setContents(f, 0, contentsBody(composeYAML))
	for _, q := range []string{"?q=" + strings.Repeat("a", contracts.ServiceQueryMaxLen+1), "?bogus=1", "?ref=a..b"} {
		if rec := doAuthJSON(f.mux, http.MethodGet, servicesURL(f.repoID, q), "", "", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("query %s: expected 400, got %d", q, rec.Code)
		}
	}
	other := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, f.cfg), middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: otherTenantID, allowExec: true}), nil).RegisterRoutes(other)
	if rec := doAuthJSON(other, http.MethodGet, servicesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("tenant-b: expected 404, got %d", rec.Code)
	}
	denied := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, f.cfg), middleware.NewRBACMiddleware(denyAllAuthz{roleScopedAuthz{tenantID: "tenant-a"}}), nil).RegisterRoutes(denied)
	if rec := doAuthJSON(denied, http.MethodGet, servicesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusForbidden {
		t.Errorf("denied: expected 403, got %d", rec.Code)
	}
	unauth := httptest.NewRecorder()
	f.mux.ServeHTTP(unauth, httptest.NewRequest(http.MethodGet, servicesURL(f.repoID, ""), nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Errorf("no credentials: expected 401, got %d", unauth.Code)
	}
	setTree(f, http.StatusInternalServerError, treeErrorShaped)
	if rec := doAuthJSON(f.mux, http.MethodGet, servicesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("upstream failure: expected 503, got %d", rec.Code)
	}
}
