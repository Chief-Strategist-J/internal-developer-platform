// Package tests verifies the Docker Engine HTTP adapter against an httptest server listening on a unix socket.
package tests

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const dockerTestAPI = "/v1.43"

func dockerEngineFixture(t *testing.T, mux *http.ServeMux) (*adapters.DockerEngineAdapter, contracts.DockerTarget) {
	t.Helper()
	dir, err := os.MkdirTemp("", "dk")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", sock)
	require.NoError(t, err)
	srv := httptest.NewUnstartedServer(mux)
	srv.Listener = ln
	srv.Start()
	t.Cleanup(srv.Close)
	params := contracts.DockerParams{EngineAPIVersion: "v1.43", MaxResponseBytes: 1 << 20}
	return adapters.NewDockerEngineAdapter(params), contracts.DockerTarget{HostID: "host_x", Type: contracts.DockerEndpointUnixSocket, Address: "unix://" + sock,
		Settings: contracts.DockerSettingsValues{RequestTimeoutSeconds: 5, PullTimeoutSeconds: 5, AppIDLabelKey: "app", DeploymentIDLabelKey: "dep"}}
}

func dockerJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func dockerStatusOf(t *testing.T, err error) int {
	t.Helper()
	var appErr *sharedErrors.ApplicationError
	require.True(t, errors.As(err, &appErr), "expected ApplicationError, got %v", err)
	return appErr.StatusCode
}

func TestDockerEngineVersionAndInfo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+dockerTestAPI+"/version", func(w http.ResponseWriter, _ *http.Request) {
		dockerJSON(w, 200, map[string]any{"Version": "25.0.1", "ApiVersion": "1.44", "MinAPIVersion": "1.24", "Os": "linux", "Arch": "amd64", "BuildTime": "2024-01-02T03:04:05Z"})
	})
	mux.HandleFunc("GET "+dockerTestAPI+"/info", func(w http.ResponseWriter, _ *http.Request) {
		dockerJSON(w, 200, map[string]any{"ContainersRunning": 2, "ContainersPaused": 1, "ContainersStopped": 3, "Images": 9, "NCPU": 4, "MemTotal": 8192, "Driver": "overlay2"})
	})
	a, target := dockerEngineFixture(t, mux)

	ver, err := a.Version(t.Context(), target)
	require.NoError(t, err)
	require.Equal(t, "25.0.1", ver.EngineVersion)
	require.Equal(t, "1.44", ver.APIVersion)
	require.NotNil(t, ver.BuildTime)

	info, err := a.Info(t.Context(), target)
	require.NoError(t, err)
	require.Equal(t, 2, info.ContainersRunning)
	require.Equal(t, int64(8192), info.MemoryTotalBytes)
	require.Equal(t, "host_x", info.HostID)
}

func TestDockerEngineContainersMapAndNeverExposeEnvValues(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+dockerTestAPI+"/containers/json", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "1", r.URL.Query().Get("all"))
		dockerJSON(w, 200, []map[string]any{{
			"Id": "abc123", "Names": []string{"/web"}, "Image": "nginx:1.25", "State": "running", "Status": "Up 1 minute", "Created": 1700000000,
			"Ports": []map[string]any{{"PrivatePort": 80, "PublicPort": 8080, "Type": "tcp"}}, "Labels": map[string]string{"app": "app_x"},
		}})
	})
	mux.HandleFunc("GET "+dockerTestAPI+"/containers/abc123/json", func(w http.ResponseWriter, _ *http.Request) {
		dockerJSON(w, 200, map[string]any{
			"Id": "abc123", "Name": "/web", "Created": "2024-01-02T03:04:05Z", "RestartCount": 2,
			"State":      map[string]any{"Status": "running", "ExitCode": 0, "StartedAt": "2024-01-02T03:04:06Z", "FinishedAt": "0001-01-01T00:00:00Z"},
			"Config":     map[string]any{"Image": "nginx:1.25", "Env": []string{"DB_PASSWORD=hunter2"}, "Cmd": []string{"nginx"}},
			"HostConfig": map[string]any{"Privileged": false, "Memory": 1024, "RestartPolicy": map[string]any{"Name": "unless-stopped"}},
		})
	})
	a, target := dockerEngineFixture(t, mux)

	list, err := a.ListContainers(t.Context(), target)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "web", list[0].Name)
	require.Equal(t, "RUNNING", list[0].State)
	require.Equal(t, "nginx", list[0].Image.Repository)
	require.Equal(t, "1.25", list[0].Image.Tag)
	require.Equal(t, "app_x", list[0].AppID)
	require.Equal(t, 8080, list[0].Ports[0].HostPort)

	insp, err := a.InspectContainer(t.Context(), target, "abc123")
	require.NoError(t, err)
	require.Equal(t, []string{"DB_PASSWORD"}, insp.EnvironmentKeys)
	require.Equal(t, contracts.DockerRestartUnlessStopped, insp.Container.RestartPolicy)
	require.Nil(t, insp.Container.FinishedAt)
	raw, _ := json.Marshal(insp)
	require.NotContains(t, string(raw), "hunter2")
}

func TestDockerEngineCreateReportsMissingImage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+dockerTestAPI+"/containers/create", func(w http.ResponseWriter, _ *http.Request) {
		dockerJSON(w, 404, map[string]string{"message": "No such image"})
	})
	a, target := dockerEngineFixture(t, mux)
	_, err := a.CreateContainer(t.Context(), target, contracts.DockerContainerSpec{Name: "web", Image: "nginx:1.25"})
	require.ErrorIs(t, err, contracts.ErrDockerImageMissing)
}

func TestDockerEngineErrorMapping(t *testing.T) {
	mux := http.NewServeMux()
	for path, status := range map[string]int{"nf": 404, "cf": 409, "bad": 400, "boom": 500, "deny": 403} {
		mux.HandleFunc("GET "+dockerTestAPI+"/containers/"+path+"/top", func(w http.ResponseWriter, _ *http.Request) { dockerJSON(w, status, map[string]string{"message": "x"}) })
	}
	a, target := dockerEngineFixture(t, mux)
	for id, want := range map[string]int{"nf": 404, "cf": 409, "bad": 400, "boom": 503, "deny": 422} {
		_, err := a.ContainerTop(t.Context(), target, id)
		require.Equal(t, want, dockerStatusOf(t, err), id)
	}
	dead := contracts.DockerTarget{HostID: "host_x", Type: contracts.DockerEndpointUnixSocket, Address: "unix:///nonexistent/docker.sock"}
	_, err := a.Info(t.Context(), dead)
	require.Equal(t, 503, dockerStatusOf(t, err))
}

func TestDockerEngineLogsDemultiplexed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+dockerTestAPI+"/containers/abc/json", func(w http.ResponseWriter, _ *http.Request) {
		dockerJSON(w, 200, map[string]any{"Id": "abc", "Name": "/web", "Config": map[string]any{"Tty": false}})
	})
	mux.HandleFunc("GET "+dockerTestAPI+"/containers/abc/logs", func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "5", r.URL.Query().Get("tail"))
		frame := func(stream byte, text string) []byte {
			hdr := make([]byte, 8)
			hdr[0] = stream
			binary.BigEndian.PutUint32(hdr[4:], uint32(len(text)))
			return append(hdr, text...)
		}
		_, _ = w.Write(frame(1, "2024-01-02T03:04:05Z hello\n"))
		_, _ = w.Write(frame(2, "2024-01-02T03:04:06Z oops\n"))
	})
	a, target := dockerEngineFixture(t, mux)
	lines, truncated, err := a.ContainerLogs(t.Context(), target, "abc", contracts.DockerLogQuery{Tail: 5})
	require.NoError(t, err)
	require.False(t, truncated)
	require.Len(t, lines, 2)
	require.Equal(t, contracts.DockerLogStdout, lines[0].Stream)
	require.Equal(t, "hello", lines[0].Message)
	require.Equal(t, contracts.DockerLogStderr, lines[1].Stream)
	require.Equal(t, time.Date(2024, 1, 2, 3, 4, 6, 0, time.UTC), lines[1].Timestamp)
}

func TestDockerEnginePullStreamError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+dockerTestAPI+"/images/create", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fromImage") == "bad:1" {
			_, _ = w.Write([]byte("{\"status\":\"Pulling\"}\n{\"error\":\"manifest unknown\"}\n"))
			return
		}
		_, _ = w.Write([]byte("{\"status\":\"Pulling\"}\n{\"status\":\"Done\"}\n"))
	})
	a, target := dockerEngineFixture(t, mux)
	require.NoError(t, a.PullImage(t.Context(), target, "good:1", ""))
	require.Equal(t, 422, dockerStatusOf(t, a.PullImage(t.Context(), target, "bad:1", "")))
}
