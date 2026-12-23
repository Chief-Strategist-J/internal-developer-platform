// Package tests verifies the Docker host service on the real Postgres registry: tenant isolation, optimistic versions, status transitions and outbox events.
package tests

import (
	"errors"

	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const dockerTestSocket = "/var/run/docker.sock"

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

func TestDockerServiceFailsClosedWhenUnconfigured(t *testing.T) {
	svc := service.NewDockerService(nil, nil, contracts.DockerParams{})
	_, err := svc.ListHosts(t.Context(), "tenant", contracts.DockerHostFilter{})
	require.Equal(t, 503, dockerStatusCode(t, err))
	_, err = svc.HostInfo(t.Context(), "tenant", "host_00000000000000000000000000")
	require.Equal(t, 503, dockerStatusCode(t, err))
}
