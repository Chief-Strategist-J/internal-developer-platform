// Package tests verifies the Docker host service on the real Postgres registry: tenant isolation, optimistic versions, status transitions and outbox events.
package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const dockerTestSocket = "/var/run/docker.sock"

type versionOnlyEngine struct {
	ports.DockerEnginePort
	version contracts.DockerHostVersion
	err     error
}

func (e *versionOnlyEngine) Version(_ context.Context, _ contracts.DockerTarget) (contracts.DockerHostVersion, error) {
	return e.version, e.err
}

func dockerTestParams() contracts.DockerParams {
	return contracts.DockerParams{
		Enabled: true, EngineAPIVersion: "v1.43", RequestTimeout: 5 * time.Second, PullTimeout: 5 * time.Second,
		DefaultConnectTime: 10 * time.Second, MaxConnectTime: 60 * time.Second, DefaultStopSeconds: 10, MaxStopSeconds: 600,
		MaxItems: 50, MaxResponseBytes: 1 << 20, DefaultLogTail: 100, MaxLogTail: 1000, AppIDLabelKey: "io.idp.app-id", DeploymentIDLabelKey: "io.idp.deployment-id",
		RequestTimeoutMaxSec: 120, PullTimeoutMaxSec: 3600, MaxLogTailCeiling: 10000, AllowedUnixSockets: []string{dockerTestSocket},
	}
}

func dockerStatusCode(t *testing.T, err error) int {
	t.Helper()
	var appErr *sharedErrors.ApplicationError
	require.True(t, errors.As(err, &appErr), "expected ApplicationError, got %v", err)
	return appErr.StatusCode
}

func TestDockerHostLifecycleLive(t *testing.T) {
	conn := getTestDatabaseConnection(t)
	defer conn.Close()
	engine := &versionOnlyEngine{version: contracts.DockerHostVersion{EngineVersion: "25.0.1", APIVersion: "1.44", OS: "linux", Architecture: "amd64"}}
	svc := service.NewDockerService(adapters.NewPostgresDockerHostAdapter(conn), engine, dockerTestParams()).WithClock(time.Now).WithEventPort(adapters.NewPostgresClusterMetadataAdapter(conn))
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, other := "docker-a-"+suffix, "docker-b-"+suffix
	t.Cleanup(func() {
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.docker_hosts WHERE tenant_id IN ($1, $2)", tenant, other)
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE tenant_id IN ($1, $2)", tenant, other)
	})
	ctx := t.Context()
	who := service.CreateActor{TenantID: tenant, ActorID: "tester"}
	eventCount := func(evtType string) int {
		return countAsTenant(t, conn, tenant, "SELECT count(*) FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE event_type = '"+evtType+"'")
	}

	_, err := svc.RegisterHost(ctx, who, contracts.RegisterDockerHostRequest{Name: "edge", Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointUnixSocket, Address: "unix:///etc/other.sock"}})
	require.Equal(t, 422, dockerStatusCode(t, err), "socket outside the allow-list is rejected")

	req := contracts.RegisterDockerHostRequest{Name: "edge", Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointUnixSocket, Address: "unix://" + dockerTestSocket}, Labels: map[string]string{"env": "dev"}}
	host, err := svc.RegisterHost(ctx, who, req)
	require.NoError(t, err)
	require.Equal(t, int64(1), host.Version)
	require.Equal(t, contracts.DockerHostRegistered, host.Status)
	require.Equal(t, 1, eventCount(contracts.EventTypeDockerHostRegistered))

	_, err = svc.RegisterHost(ctx, who, req)
	require.Equal(t, 409, dockerStatusCode(t, err), "duplicate name")

	_, err = svc.GetHost(ctx, other, host.ID)
	require.Equal(t, 404, dockerStatusCode(t, err), "another tenant cannot see the host")

	page, err := svc.ListHosts(ctx, tenant, contracts.DockerHostFilter{Label: "env=dev"})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	page, err = svc.ListHosts(ctx, tenant, contracts.DockerHostFilter{Status: contracts.DockerHostConnected})
	require.NoError(t, err)
	require.Empty(t, page.Items)

	_, err = svc.HostInfo(ctx, tenant, host.ID)
	require.Equal(t, 409, dockerStatusCode(t, err), "engine is not reachable before connect")

	engine.err = sharedErrors.NewDownstreamUnavailableError("down")
	_, err = svc.ConnectHost(ctx, who, host.ID, contracts.ConnectDockerHostRequest{})
	require.Equal(t, 503, dockerStatusCode(t, err))
	got, err := svc.GetHost(ctx, tenant, host.ID)
	require.NoError(t, err)
	require.Equal(t, contracts.DockerHostUnreachable, got.Status)
	require.Equal(t, int64(2), got.Version)
	require.Equal(t, 1, eventCount(contracts.EventTypeDockerHostUnreachable))

	engine.err = nil
	connected, err := svc.ConnectHost(ctx, who, host.ID, contracts.ConnectDockerHostRequest{})
	require.NoError(t, err)
	require.Equal(t, contracts.DockerHostConnected, connected.Status)
	require.Equal(t, "25.0.1", connected.Engine.EngineVersion)
	require.NotNil(t, connected.LastConnectedAt)
	require.Equal(t, 1, eventCount(contracts.EventTypeDockerHostConnected))

	labels := map[string]string{"env": "prod"}
	_, err = svc.UpdateHost(ctx, who, host.ID, "", contracts.UpdateDockerHostRequest{Labels: labels})
	require.Equal(t, 428, dockerStatusCode(t, err), "If-Match is required")
	_, err = svc.UpdateHost(ctx, who, host.ID, `"1"`, contracts.UpdateDockerHostRequest{Labels: labels})
	require.Equal(t, 412, dockerStatusCode(t, err), "stale version")
	updated, err := svc.UpdateHost(ctx, who, host.ID, fmt.Sprintf(`"%d"`, connected.Version), contracts.UpdateDockerHostRequest{Labels: labels})
	require.NoError(t, err)
	require.Equal(t, connected.Version+1, updated.Version)
	require.Equal(t, "prod", updated.Labels["env"])

	disabled := true
	updated, err = svc.UpdateHost(ctx, who, host.ID, fmt.Sprintf(`"%d"`, updated.Version), contracts.UpdateDockerHostRequest{Disabled: &disabled})
	require.NoError(t, err)
	require.Equal(t, contracts.DockerHostDisabled, updated.Status)

	require.Equal(t, 412, dockerStatusCode(t, svc.DeleteHost(ctx, who, host.ID, `"1"`)))
	require.NoError(t, svc.DeleteHost(ctx, who, host.ID, fmt.Sprintf(`"%d"`, updated.Version)))
	_, err = svc.GetHost(ctx, tenant, host.ID)
	require.Equal(t, 404, dockerStatusCode(t, err))
	require.Equal(t, 1, eventCount(contracts.EventTypeDockerHostRemoved))
}

func TestDockerServiceFailsClosedWhenUnconfigured(t *testing.T) {
	svc := service.NewDockerService(nil, nil, contracts.DockerParams{})
	_, err := svc.ListHosts(t.Context(), "tenant", contracts.DockerHostFilter{})
	require.Equal(t, 503, dockerStatusCode(t, err))
	_, err = svc.HostInfo(t.Context(), "tenant", "host_00000000000000000000000000")
	require.Equal(t, 503, dockerStatusCode(t, err))
}
