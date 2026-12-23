// Package tests verifies the per-tenant Docker settings: ceiling validation, effective resolution and the real Postgres store with RLS and If-Match.
package tests

import (
	"context"

	"testing"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
)

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }

func TestDockerSettingsRulesCeilingsAndResolution(t *testing.T) {
	p := dockerTestParams()
	require.NoError(t, rules.DockerValidateSettings(contracts.DockerSettingsOverrides{}, p))
	for name, o := range map[string]contracts.DockerSettingsOverrides{
		"request timeout above ceiling": {RequestTimeoutSeconds: intPtr(p.RequestTimeoutMaxSec + 1)},
		"pull timeout zero":             {PullTimeoutSeconds: intPtr(0)},
		"max tail above ceiling":        {MaxLogTail: intPtr(p.MaxLogTailCeiling + 1)},
		"default tail above max":        {DefaultLogTail: intPtr(p.MaxLogTail + 1)},
		"label key uppercase":           {AppIDLabelKey: strPtr("App")},
		"label keys equal":              {AppIDLabelKey: strPtr("x.y"), DeploymentIDLabelKey: strPtr("x.y")},
	} {
		require.Equal(t, 400, dockerStatusCode(t, rules.DockerValidateSettings(o, p)), name)
	}
	view := rules.DockerSettingsViewOf(p, &contracts.DockerSettingsRow{Version: 3, Overrides: contracts.DockerSettingsOverrides{MaxLogTail: intPtr(2000)}})
	require.Equal(t, 2000, view.Settings.MaxLogTail)
	require.Equal(t, contracts.DockerSettingSourceTenant, view.Source[contracts.DockerSettingMaxLogTail])
	require.Equal(t, contracts.DockerSettingSourceDefault, view.Source[contracts.DockerSettingRequestTimeout])
	require.Equal(t, int64(3), view.Version)
	require.Equal(t, p.MaxLogTailCeiling, view.Ceilings.MaxLogTailCeiling)
}

func registerConnectedDockerHost(t *testing.T, ctx context.Context, svc *service.DockerService, who service.CreateActor) string {
	t.Helper()
	host, err := svc.RegisterHost(ctx, who, contracts.RegisterDockerHostRequest{Name: "settings-host", Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointUnixSocket, Address: "unix://" + dockerTestSocket}})
	require.NoError(t, err)
	_, err = svc.ConnectHost(ctx, who, host.ID, contracts.ConnectDockerHostRequest{})
	require.NoError(t, err)
	return host.ID
}
