// Package tests verifies the per-tenant Docker settings: ceiling validation, effective resolution and the real Postgres store with RLS and If-Match.
package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
)

type targetSpyEngine struct {
	ports.DockerEnginePort
	got contracts.DockerTarget
}

func (e *targetSpyEngine) Info(_ context.Context, t contracts.DockerTarget) (contracts.DockerHostInfo, error) {
	e.got = t
	return contracts.DockerHostInfo{}, nil
}

func (e *targetSpyEngine) Version(_ context.Context, _ contracts.DockerTarget) (contracts.DockerHostVersion, error) {
	return contracts.DockerHostVersion{}, nil
}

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

func TestDockerSettingsLive(t *testing.T) {
	conn := getTestDatabaseConnection(t)
	defer conn.Close()
	engine := &targetSpyEngine{}
	svc := service.NewDockerService(adapters.NewPostgresDockerHostAdapter(conn), engine, dockerTestParams()).WithClock(time.Now).
		WithSettings(adapters.NewPostgresDockerSettingsAdapter(conn)).WithEventPort(adapters.NewPostgresClusterMetadataAdapter(conn))
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, other := "dset-a-"+suffix, "dset-b-"+suffix
	t.Cleanup(func() {
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.docker_settings WHERE tenant_id IN ($1, $2)", tenant, other)
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.docker_hosts WHERE tenant_id IN ($1, $2)", tenant, other)
		_, _ = conn.Exec("DELETE FROM kubernetes_workload_provisioning.cluster_outbox_events WHERE tenant_id IN ($1, $2)", tenant, other)
	})
	ctx := t.Context()
	who := service.CreateActor{TenantID: tenant, ActorID: "tester"}

	view, err := svc.GetSettings(ctx, tenant)
	require.NoError(t, err)
	require.Equal(t, int64(0), view.Version)
	require.Equal(t, contracts.DockerSettingSourceDefault, view.Source[contracts.DockerSettingPullTimeout])

	_, err = svc.PutSettings(ctx, who, `"1"`, contracts.UpdateDockerSettingsRequest{MaxLogTail: intPtr(2000)})
	require.Equal(t, 412, dockerStatusCode(t, err), "first write must not carry If-Match")
	_, err = svc.PutSettings(ctx, who, "", contracts.UpdateDockerSettingsRequest{MaxLogTail: intPtr(dockerTestParams().MaxLogTailCeiling + 1)})
	require.Equal(t, 400, dockerStatusCode(t, err))

	created, err := svc.PutSettings(ctx, who, "", contracts.UpdateDockerSettingsRequest{MaxLogTail: intPtr(2000), AppIDLabelKey: strPtr("acme.app")})
	require.NoError(t, err)
	require.Equal(t, int64(1), created.Version)
	require.Equal(t, 2000, created.Settings.MaxLogTail)
	require.Equal(t, "acme.app", created.Settings.AppIDLabelKey)

	_, err = svc.PutSettings(ctx, who, "", contracts.UpdateDockerSettingsRequest{MaxLogTail: intPtr(3000)})
	require.Equal(t, 428, dockerStatusCode(t, err), "If-Match is required once a row exists")
	_, err = svc.PutSettings(ctx, who, `"9"`, contracts.UpdateDockerSettingsRequest{MaxLogTail: intPtr(3000)})
	require.Equal(t, 412, dockerStatusCode(t, err))

	replaced, err := svc.PutSettings(ctx, who, `"1"`, contracts.UpdateDockerSettingsRequest{PullTimeoutSeconds: intPtr(900)})
	require.NoError(t, err)
	require.Equal(t, int64(2), replaced.Version)
	require.Equal(t, 900, replaced.Settings.PullTimeoutSeconds)
	require.Equal(t, dockerTestParams().MaxLogTail, replaced.Settings.MaxLogTail, "omitted override falls back to the default")
	require.Equal(t, contracts.DockerSettingSourceDefault, replaced.Source[contracts.DockerSettingMaxLogTail])

	otherView, err := svc.GetSettings(ctx, other)
	require.NoError(t, err)
	require.Equal(t, int64(0), otherView.Version, "another tenant does not see the override")

	hostID := registerConnectedDockerHost(t, ctx, svc, who)
	_, err = svc.HostInfo(ctx, tenant, hostID)
	require.NoError(t, err)
	require.Equal(t, 900, engine.got.Settings.PullTimeoutSeconds, "resolved tenant settings reach the engine call")
	require.Equal(t, dockerTestParams().DeploymentIDLabelKey, engine.got.Settings.DeploymentIDLabelKey)

	require.Equal(t, 412, dockerStatusCode(t, svc.ResetSettings(ctx, who, `"1"`)))
	require.NoError(t, svc.ResetSettings(ctx, who, `"2"`))
	reset, err := svc.GetSettings(ctx, tenant)
	require.NoError(t, err)
	require.Equal(t, int64(0), reset.Version)
	require.NoError(t, svc.ResetSettings(ctx, who, ""), "reset without a row is a no-op")
}

func registerConnectedDockerHost(t *testing.T, ctx context.Context, svc *service.DockerService, who service.CreateActor) string {
	t.Helper()
	host, err := svc.RegisterHost(ctx, who, contracts.RegisterDockerHostRequest{Name: "settings-host", Endpoint: contracts.DockerHostEndpoint{Type: contracts.DockerEndpointUnixSocket, Address: "unix://" + dockerTestSocket}})
	require.NoError(t, err)
	_, err = svc.ConnectHost(ctx, who, host.ID, contracts.ConnectDockerHostRequest{})
	require.NoError(t, err)
	return host.ID
}
