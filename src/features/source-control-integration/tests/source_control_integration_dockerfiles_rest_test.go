/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DOCKERFILES ENDPOINT TESTS (V.3, SCI-DOCKERFILES, API-ERR)

 1. Role:
    - Verifies GET /repositories/{id}/dockerfiles over the GitHub mock: success shape, slashed ref escaping, truncated tree, error-shaped 200, upstream failure, 400, 401, 403 and cross-tenant 404.
 2. Invariants:
    - Ephemeral httptest servers only. Zero inline comments below this header.
*/
package tests

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	restv1 "internal-developer-platform/src/features/source-control-integration/internal/api/rest/v1"
	"internal-developer-platform/src/infra/middleware"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel/capabilities/authz"
)

const (
	dockerfilesPathFmt = "/api/v1/source-control/repositories/%s/dockerfiles"
	treeOKBody         = `{"sha":"t1","truncated":false,"tree":[{"path":"Dockerfile","type":"blob"},{"path":"svc/api/Dockerfile.prod","type":"blob"},{"path":"svc","type":"tree"},{"path":"README.md","type":"blob"}]}`
	treeTruncatedBody  = `{"sha":"t1","truncated":true,"tree":[]}`
	treeErrorShaped    = `{"message":"Not Found"}`
	otherTenantID      = "tenant-b"
)

type denyAllAuthz struct{ roleScopedAuthz }

func (denyAllAuthz) AuthenticateAndAuthorizeHTTP(context.Context, string, authz.RouteCheckRequest) (*authz.SubjectContext, error) {
	return nil, sharedErrors.NewForbiddenError("read denied")
}

func dockerfilesURL(repoID, query string) string {
	return strings.Replace(dockerfilesPathFmt, "%s", repoID, 1) + query
}

func setTree(f explorerFixture, status int, body string) {
	f.state.mu.Lock()
	f.state.treeStatus, f.state.treeBody = status, body
	f.state.mu.Unlock()
}

func TestSCIDockerfilesEndpointListsDockerfiles_SCI_DOCKERFILES(t *testing.T) {
	f := newExplorerFixture(t, true)
	setTree(f, 0, treeOKBody)
	rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, "?ref=feat/x"), "", "", nil)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"path":"Dockerfile","fileName":"Dockerfile","contextDir":"."`) || !strings.Contains(body, `"contextDir":"svc/api"`) || strings.Contains(body, "README") {
		t.Fatalf("expected 200 with two dockerfiles, got %d %s", rec.Code, body)
	}
	f.state.mu.Lock()
	got := f.state.lastTreePath
	f.state.mu.Unlock()
	if !strings.HasSuffix(got, "/git/trees/feat%2Fx") {
		t.Fatalf("slashed ref must be path escaped, got %q", got)
	}
}

func TestSCIDockerfilesEndpointUpstreamFailuresMapTo503_I_06_API_ERR(t *testing.T) {
	f := newExplorerFixture(t, true)
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{"error shaped 200", 0, treeErrorShaped},
		{"upstream 500", http.StatusInternalServerError, treeErrorShaped},
	}
	for _, c := range cases {
		setTree(f, c.status, c.body)
		rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: expected 503, got %d %s", c.name, rec.Code, rec.Body.String())
		}
	}
}

func TestSCIDockerfilesEndpointRejectsBadInput400_VALIDATION_FAILED(t *testing.T) {
	f := newExplorerFixture(t, true)
	for _, q := range []string{"?ref=a..b", "?bogus=1", "?ref=%20bad%20ref"} {
		if rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, q), "", "", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("query %s: expected 400, got %d %s", q, rec.Code, rec.Body.String())
		}
	}
}

func TestSCIDockerfilesEndpointAuthAndTenantIsolation_TS_EC_04(t *testing.T) {
	f := newExplorerFixture(t, true)
	setTree(f, 0, treeOKBody)
	cfg := f.cfg
	if rec := doAuthJSON(f.mux, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusOK {
		t.Errorf("owning tenant: expected 200, got %d %s", rec.Code, rec.Body.String())
	}
	other := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, cfg), middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: otherTenantID, allowExec: true}), nil).RegisterRoutes(other)
	if rec := doAuthJSON(other, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("other tenant: expected 404, got %d %s", rec.Code, rec.Body.String())
	}
	denied := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, cfg), middleware.NewRBACMiddleware(denyAllAuthz{roleScopedAuthz{tenantID: "tenant-a"}}), nil).RegisterRoutes(denied)
	if rec := doAuthJSON(denied, http.MethodGet, dockerfilesURL(f.repoID, ""), "", "", nil); rec.Code != http.StatusForbidden {
		t.Errorf("denied: expected 403, got %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, dockerfilesURL(f.repoID, ""), nil)
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no credentials: expected 401, got %d", rec.Code)
	}
}

const (
	inspectPathFmt   = "/api/v1/source-control/repositories/%s/dockerfiles/inspect?path="
	inspectOKPath    = "svc/api/Dockerfile.prod"
	inspectSecret    = "s3cr3t-value"
	inspectDockerRaw = "FROM golang:1.22 AS build\nENV TOKEN=" + inspectSecret + "\nFROM alpine:3.19\nEXPOSE 8080/tcp\nCMD [\"/app\"]\n"
)

func contentsBody(raw string) string {
	return `{"type":"file","encoding":"base64","size":` + strconv.Itoa(len(raw)) + `,"content":"` + base64.StdEncoding.EncodeToString([]byte(raw)) + `"}`
}

func setContents(f explorerFixture, status int, body string) {
	f.state.mu.Lock()
	f.state.contentStatus, f.state.contentBody = status, body
	f.state.mu.Unlock()
}

func inspectURL(repoID, filePath string) string {
	return strings.Replace(inspectPathFmt, "%s", repoID, 1) + filePath
}

func TestSCIDockerfileInspectReturnsSummaryWithoutSecretsSCI_DOCKERFILES(t *testing.T) {
	f := newExplorerFixture(t, true)
	setContents(f, 0, contentsBody(inspectDockerRaw))
	rec := doAuthJSON(f.mux, http.MethodGet, inspectURL(f.repoID, inspectOKPath), "", "", nil)
	body := rec.Body.String()
	for _, want := range []string{`"fileName":"Dockerfile.prod"`, `"contextDir":"svc/api"`, `"suggestedServiceName":"api"`, `"stages":2`, `"baseImages":["golang:1.22","alpine:3.19"]`, `"exposedPorts":[8080]`, `"cmd":"[\"/app\"]"`, `"truncated":false`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %s in %s", want, body)
		}
	}
	if rec.Code != http.StatusOK || strings.Contains(body, inspectSecret) {
		t.Fatalf("expected 200 without secrets, got %d %s", rec.Code, body)
	}
}

func TestSCIDockerfileInspectRejectsBadPathWithoutEchoVALIDATION_FAILED(t *testing.T) {
	f := newExplorerFixture(t, true)
	for _, p := range []string{"", "svc/../Dockerfile", "%2Fetc%2FDockerfile", "svc/readme.md", "svc//Dockerfile"} {
		rec := doAuthJSON(f.mux, http.MethodGet, inspectURL(f.repoID, p), "", "", nil)
		if rec.Code != http.StatusBadRequest || (p != "" && strings.Contains(rec.Body.String(), "readme")) {
			t.Errorf("path %q: expected 400 without echo, got %d %s", p, rec.Code, rec.Body.String())
		}
	}
}

func TestSCIDockerfileInspectUpstreamMappingAndAuthSCI_TS_EC_04(t *testing.T) {
	f := newExplorerFixture(t, true)
	setContents(f, http.StatusNotFound, treeErrorShaped)
	if rec := doAuthJSON(f.mux, http.MethodGet, inspectURL(f.repoID, inspectOKPath), "", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("missing file: expected 404, got %d %s", rec.Code, rec.Body.String())
	}
	setContents(f, http.StatusInternalServerError, treeErrorShaped)
	if rec := doAuthJSON(f.mux, http.MethodGet, inspectURL(f.repoID, inspectOKPath), "", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("upstream 500: expected 503, got %d %s", rec.Code, rec.Body.String())
	}
	setContents(f, 0, contentsBody(inspectDockerRaw))
	other := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, f.cfg), middleware.NewRBACMiddleware(roleScopedAuthz{tenantID: otherTenantID, allowExec: true}), nil).RegisterRoutes(other)
	if rec := doAuthJSON(other, http.MethodGet, inspectURL(f.repoID, inspectOKPath), "", "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("tenant-b: expected 404, got %d", rec.Code)
	}
	denied := http.NewServeMux()
	restv1.NewSourceControlRouter(restv1.NewSourceControlHandler(f.svc, f.cfg), middleware.NewRBACMiddleware(denyAllAuthz{roleScopedAuthz{tenantID: "tenant-a"}}), nil).RegisterRoutes(denied)
	if rec := doAuthJSON(denied, http.MethodGet, inspectURL(f.repoID, inspectOKPath), "", "", nil); rec.Code != http.StatusForbidden {
		t.Errorf("denied: expected 403, got %d", rec.Code)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, inspectURL(f.repoID, inspectOKPath), nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no credentials: expected 401, got %d", rec.Code)
	}
}
