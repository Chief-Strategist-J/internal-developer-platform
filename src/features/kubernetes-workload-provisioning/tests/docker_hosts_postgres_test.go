/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DOCKER HOSTS & SETTINGS HTTP + POSTGRES TEST SUITE (V.3 role 14)

 1. Purpose:
    - Exercises the full kubernetesworkloadprovisioning.BuildModule Docker HTTP router against real
    PostgreSQL (docker_hosts, docker_settings, cluster_outbox_events), real middlewaretest.NewIdempotencyMiddleware,
    and a real Unix-socket Docker Engine HTTP test server.
 2. Invariants:
    - Zero Fake/Mock/Stub/InMemory types; every function <= 28 total lines and <= 5 parameters.
    - Zero inline comments below package declaration.
*/

package tests

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware/middlewaretest"
	"internal-developer-platform/src/shared/types"
)

func loadDockerModuleConfig(t *testing.T, allowedSockets []string) *config.AppConfig {
	t.Helper()
	cfg, err := config.LoadConfig("../../../../config/default.yaml")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	cfg.Kubernetes.Docker.AllowedUnixSockets = allowedSockets
	return cfg
}

func startUnixDockerEngine(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "kwp-dk-")
	if err != nil {
		t.Fatalf("mkdtemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "docker.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	srv := httptest.NewUnstartedServer(dockerEngineMux())
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	return sock
}

func dockerEngineMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1.44/version", func(w http.ResponseWriter, _ *http.Request) {
		writeEngineJSON(w, 200, map[string]any{"Version": "26.1.0", "ApiVersion": "1.44", "Os": "linux", "Arch": "amd64"})
	})
	mux.HandleFunc("GET /v1.44/info", func(w http.ResponseWriter, _ *http.Request) {
		writeEngineJSON(w, 200, map[string]any{"ContainersRunning": 1, "ContainersPaused": 0, "ContainersStopped": 0, "Images": 2, "NCPU": 4, "MemTotal": 4096})
	})
	mux.HandleFunc("GET /v1.44/events", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	})
	mux.HandleFunc("GET /v1.44/containers/json", func(w http.ResponseWriter, _ *http.Request) {
		writeEngineJSON(w, 200, []map[string]any{{"Id": "c1", "Names": []string{"/web"}, "Image": "nginx:1.27", "State": "running"}})
	})
	mux.HandleFunc("GET /v1.44/networks", func(w http.ResponseWriter, _ *http.Request) {
		writeEngineJSON(w, 200, []map[string]any{{"Id": "net1", "Name": "bridge", "Driver": "bridge"}})
	})
	mux.HandleFunc("GET /v1.44/volumes", func(w http.ResponseWriter, _ *http.Request) {
		writeEngineJSON(w, 200, map[string]any{"Volumes": []map[string]any{{"Name": "vol1", "Driver": "local"}}})
	})
	mux.HandleFunc("GET /v1.44/images/json", func(w http.ResponseWriter, _ *http.Request) {
		writeEngineJSON(w, 200, []map[string]any{{"Id": "sha256:1111", "RepoTags": []string{"nginx:1.27"}, "Size": 1024}})
	})
	return mux
}

func writeEngineJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func buildDockerModuleMux(t *testing.T, pool *sql.DB, cfg *config.AppConfig) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mod := kubernetesworkloadprovisioning.BuildModule(kubernetesworkloadprovisioning.ModuleDeps{
		DB:                    pool,
		Config:                cfg,
		IdempotencyMiddleware: middlewaretest.NewIdempotencyMiddleware(),
	})
	mod.RegisterRoutes(mux)
	return middlewaretest.As(mux)
}

type dockerHTTPReq struct {
	method  string
	path    string
	tenant  string
	ifMatch string
	idemKey string
	body    any
}

func doDockerHTTP(h http.Handler, r dockerHTTPReq) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if r.body != nil {
		_ = json.NewEncoder(&buf).Encode(r.body)
	}
	req := httptest.NewRequest(r.method, r.path, &buf)
	req.Header.Set("X-Tenant-Id", r.tenant)
	req.Header.Set("X-Request-Id", fmt.Sprintf("req-dk-%d", time.Now().UnixNano()))
	if r.ifMatch != "" {
		req.Header.Set("If-Match", r.ifMatch)
	}
	if r.idemKey != "" {
		req.Header.Set("Idempotency-Key", r.idemKey)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func cleanupDockerTenants(t *testing.T, pool *sql.DB, tenants ...string) {
	t.Helper()
	for _, tid := range tenants {
		_, _ = pool.Exec(`DELETE FROM kubernetes_workload_provisioning.docker_settings WHERE tenant_id = $1`, tid)
		_, _ = pool.Exec(`DELETE FROM kubernetes_workload_provisioning.docker_hosts WHERE tenant_id = $1`, tid)
		_, _ = pool.Exec(`DELETE FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE tenant_id = $1`, tid)
	}
}

func TestDockerHosts_AllowListRejectionViaModuleHTTP(t *testing.T) {
	pool := getTestDatabaseConnection(t)
	defer pool.Close()
	tenant := fmt.Sprintf("dk-deny-%d", time.Now().UnixNano())
	t.Cleanup(func() { cleanupDockerTenants(t, pool, tenant) })
	h := buildDockerModuleMux(t, pool, loadDockerModuleConfig(t, nil))
	unixReq := contracts.RegisterDockerHostRequest{Name: "edge", Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointUnixSocket, Address: "unix:///var/run/docker.sock"}}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPost, path: "/api/v1/docker/hosts", tenant: tenant, idemKey: "k1-" + tenant, body: unixReq}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty allowlist must reject unix socket with 422, got %d: %s", r.Code, r.Body.String())
	}
	tcpReq := contracts.RegisterDockerHostRequest{Name: "edge-tcp", Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointTCPTLS, Address: "tcp://10.0.0.10:2376"}}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPost, path: "/api/v1/docker/hosts", tenant: tenant, idemKey: "k2-" + tenant, body: tcpReq}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty allowlist must reject tcp host with 422, got %d: %s", r.Code, r.Body.String())
	}
}

func TestDockerHosts_ModuleHTTPRegisterConnectReadsUpdateDelete(t *testing.T) {
	pool := getTestDatabaseConnection(t)
	defer pool.Close()
	sock := startUnixDockerEngine(t)
	suf := fmt.Sprintf("%d", time.Now().UnixNano())
	tA, tB := "dk-http-a-"+suf, "dk-http-b-"+suf
	t.Cleanup(func() { cleanupDockerTenants(t, pool, tA, tB) })
	h := buildDockerModuleMux(t, pool, loadDockerModuleConfig(t, []string{sock}))
	req := contracts.RegisterDockerHostRequest{
		Name: "edge-" + suf, Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointUnixSocket, Address: "unix://" + sock},
		Labels: map[string]string{"env": "dev"},
	}
	rec := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPost, path: "/api/v1/docker/hosts", tenant: tA, idemKey: "reg-" + suf, body: req})
	if rec.Code != http.StatusCreated || rec.Header().Get("ETag") != `"1"` {
		t.Fatalf("register host failed: %d etag=%q %s", rec.Code, rec.Header().Get("ETag"), rec.Body.String())
	}
	var env types.ApiResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	raw, _ := json.Marshal(env.Data)
	var host contracts.DockerHost
	_ = json.Unmarshal(raw, &host)
	verifyDockerHostEngineAndLifecycle(t, h, dockerHostCheck{tA: tA, tB: tB, hostID: host.ID, suf: suf})
}

type dockerHostCheck struct {
	tA     string
	tB     string
	hostID string
	suf    string
}

func verifyDockerHostEngineAndLifecycle(t *testing.T, h http.Handler, c dockerHostCheck) {
	t.Helper()
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodGet, path: "/api/v1/docker/hosts/" + c.hostID, tenant: c.tB}); r.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant host get must be 404, got %d", r.Code)
	}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodGet, path: "/api/v1/docker/hosts/" + c.hostID + "/info", tenant: c.tA}); r.Code != http.StatusConflict {
		t.Fatalf("unconnected host info must be 409, got %d", r.Code)
	}
	conn := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPost, path: "/api/v1/docker/hosts/" + c.hostID + "/connect", tenant: c.tA, idemKey: "con-" + c.suf})
	if conn.Code != http.StatusOK || conn.Header().Get("ETag") != `"2"` {
		t.Fatalf("connect failed: %d etag=%q %s", conn.Code, conn.Header().Get("ETag"), conn.Body.String())
	}
	for _, p := range []string{"/info", "/version", "/stats", "/events", "/containers", "/networks", "/volumes", "/images"} {
		if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodGet, path: "/api/v1/docker/hosts/" + c.hostID + p, tenant: c.tA}); r.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", p, r.Code, r.Body.String())
		}
	}
	verifyDockerHostPatchAndDelete(t, h, c.tA, c.hostID, c.suf)
}

func verifyDockerHostPatchAndDelete(t *testing.T, h http.Handler, tenant, hostID, suf string) {
	t.Helper()
	path := "/api/v1/docker/hosts/" + hostID
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPatch, path: path, tenant: tenant, idemKey: "p0-" + suf, body: map[string]any{"labels": map[string]string{"env": "prod"}}}); r.Code != http.StatusPreconditionRequired {
		t.Fatalf("patch without If-Match must be 428, got %d", r.Code)
	}
	up := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPatch, path: path, tenant: tenant, ifMatch: `"2"`, idemKey: "p1-" + suf, body: map[string]any{"labels": map[string]string{"env": "prod"}}})
	if up.Code != http.StatusOK || up.Header().Get("ETag") != `"3"` {
		t.Fatalf("patch failed: %d etag=%q %s", up.Code, up.Header().Get("ETag"), up.Body.String())
	}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodDelete, path: path, tenant: tenant, ifMatch: `"2"`, idemKey: "d0-" + suf}); r.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale delete must be 412, got %d", r.Code)
	}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodDelete, path: path, tenant: tenant, ifMatch: `"3"`, idemKey: "d1-" + suf}); r.Code != http.StatusNoContent {
		t.Fatalf("delete failed: %d %s", r.Code, r.Body.String())
	}
}

func TestDockerSettings_ModuleHTTPGetPutDeleteLifecycle(t *testing.T) {
	pool := getTestDatabaseConnection(t)
	defer pool.Close()
	suf := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant := "dk-set-" + suf
	t.Cleanup(func() { cleanupDockerTenants(t, pool, tenant) })
	h := buildDockerModuleMux(t, pool, loadDockerModuleConfig(t, nil))
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodGet, path: "/api/v1/docker/settings", tenant: tenant}); r.Code != http.StatusOK {
		t.Fatalf("get settings failed: %d %s", r.Code, r.Body.String())
	}
	put1 := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPut, path: "/api/v1/docker/settings", tenant: tenant, idemKey: "s1-" + suf, body: map[string]any{"maxLogTail": 2500}})
	if put1.Code != http.StatusOK || put1.Header().Get("ETag") != `"1"` {
		t.Fatalf("put1 failed: %d etag=%q %s", put1.Code, put1.Header().Get("ETag"), put1.Body.String())
	}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPut, path: "/api/v1/docker/settings", tenant: tenant, idemKey: "s2-" + suf, body: map[string]any{"maxLogTail": 3000}}); r.Code != http.StatusPreconditionRequired {
		t.Fatalf("put2 without If-Match must be 428, got %d", r.Code)
	}
	put2 := doDockerHTTP(h, dockerHTTPReq{method: http.MethodPut, path: "/api/v1/docker/settings", tenant: tenant, ifMatch: `"1"`, idemKey: "s3-" + suf, body: map[string]any{"pullTimeoutSeconds": 900}})
	if put2.Code != http.StatusOK || put2.Header().Get("ETag") != `"2"` {
		t.Fatalf("put2 failed: %d etag=%q %s", put2.Code, put2.Header().Get("ETag"), put2.Body.String())
	}
	if r := doDockerHTTP(h, dockerHTTPReq{method: http.MethodDelete, path: "/api/v1/docker/settings", tenant: tenant, ifMatch: `"2"`, idemKey: "sd-" + suf}); r.Code != http.StatusNoContent {
		t.Fatalf("delete settings failed: %d %s", r.Code, r.Body.String())
	}
}
