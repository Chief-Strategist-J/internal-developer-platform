/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SOURCE CONTROL DOCKERFILES ENDPOINT TESTS (V.3, SCI-DOCKERFILES, API-ERR)

 1. Role:
    - Verifies GET /repositories/{id}/dockerfiles over the GitHub mock: success shape, slashed ref escaping, truncated tree, error-shaped 200, upstream failure, 400, 401, 403 and cross-tenant 404.
 2. Invariants:
    - Ephemeral httptest servers only. Zero inline comments below this header.
*/
package tests

import (
	"encoding/base64"

	"strconv"
	"strings"
)

const (
	dockerfilesPathFmt = "/api/v1/source-control/repositories/%s/dockerfiles"
	treeOKBody         = `{"sha":"t1","truncated":false,"tree":[{"path":"Dockerfile","type":"blob"},{"path":"svc/api/Dockerfile.prod","type":"blob"},{"path":"svc","type":"tree"},{"path":"README.md","type":"blob"}]}`
	treeTruncatedBody  = `{"sha":"t1","truncated":true,"tree":[]}`
	treeErrorShaped    = `{"message":"Not Found"}`
	otherTenantID      = "tenant-b"
)

func dockerfilesURL(repoID, query string) string {
	return strings.Replace(dockerfilesPathFmt, "%s", repoID, 1) + query
}

func setTree(f explorerFixture, status int, body string) {
	f.state.mu.Lock()
	f.state.treeStatus, f.state.treeBody = status, body
	f.state.mu.Unlock()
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
