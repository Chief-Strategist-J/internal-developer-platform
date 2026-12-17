package kubernetesworkloadprovisioning

import (
	"context"
	"time"

	restv1 "internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/config"
)

type dockerSecretPortAdapter struct {
	bridge DockerSecretsBridge
}

func (a *dockerSecretPortAdapter) Resolve(ctx context.Context, tenantID string, ref contracts.SecretRef) (string, error) {
	return a.bridge.ResolveDockerSecret(ctx, tenantID, DockerSecretRef{Path: ref.Path, PublicID: ref.PublicID, Key: ref.Key, Version: ref.Version})
}

func buildDockerRouter(deps ModuleDeps) *restv1.DockerRouter {
	if deps.Config == nil || deps.DB == nil {
		return nil
	}
	params := dockerParams(deps.Config)
	svc := service.NewDockerService(adapters.NewPostgresDockerHostAdapter(deps.DB), adapters.NewDockerEngineAdapter(params), params).
		WithSettings(adapters.NewPostgresDockerSettingsAdapter(deps.DB)).
		WithEventPort(adapters.NewPostgresClusterMetadataAdapter(deps.DB))
	if deps.DockerSecrets != nil {
		svc.WithSecrets(&dockerSecretPortAdapter{bridge: deps.DockerSecrets})
	}
	if deps.ImageSecGuard != nil {
		svc.WithImageAdmission(deps.ImageSecGuard)
	}
	if deps.DockerVolumeApproval != nil {
		svc.WithVolumeApproval(deps.DockerVolumeApproval)
	}
	return restv1.NewDockerRouter(restv1.NewDockerHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
}

func dockerParams(cfg *config.AppConfig) contracts.DockerParams {
	c := cfg.Kubernetes.Docker
	return contracts.DockerParams{
		Enabled:              dockerConfigComplete(c),
		EngineAPIVersion:     c.EngineAPIVersion,
		RequestTimeout:       time.Duration(c.RequestTimeoutSeconds) * time.Second,
		PullTimeout:          time.Duration(c.PullTimeoutSeconds) * time.Second,
		DefaultConnectTime:   time.Duration(c.DefaultConnectTimeoutSeconds) * time.Second,
		MaxConnectTime:       time.Duration(c.MaxConnectTimeoutSeconds) * time.Second,
		DefaultStopSeconds:   c.DefaultStopTimeoutSeconds,
		MaxStopSeconds:       c.MaxStopTimeoutSeconds,
		MaxItems:             c.MaxItems,
		MaxResponseBytes:     c.MaxResponseBytes,
		DefaultLogTail:       c.DefaultLogTail,
		MaxLogTail:           c.MaxLogTail,
		AppIDLabelKey:        c.AppIDLabelKey,
		DeploymentIDLabelKey: c.DeploymentIDLabelKey,
		RequestTimeoutMaxSec: c.RequestTimeoutSecondsMax,
		PullTimeoutMaxSec:    c.PullTimeoutSecondsMax,
		MaxLogTailCeiling:    c.MaxLogTailCeiling,
		AllowedUnixSockets:   c.AllowedUnixSockets,
		AllowedTCPHosts:      c.AllowedTCPHosts,
	}
}

func dockerConfigComplete(c config.DockerHostConfig) bool {
	return c.Enabled && c.EngineAPIVersion != "" && c.RequestTimeoutSeconds > 0 && c.PullTimeoutSeconds > 0 &&
		c.DefaultConnectTimeoutSeconds > 0 && c.MaxConnectTimeoutSeconds >= c.DefaultConnectTimeoutSeconds &&
		c.DefaultStopTimeoutSeconds > 0 && c.MaxStopTimeoutSeconds >= c.DefaultStopTimeoutSeconds &&
		c.RequestTimeoutSecondsMax >= c.RequestTimeoutSeconds && c.PullTimeoutSecondsMax >= c.PullTimeoutSeconds && c.MaxLogTailCeiling >= c.MaxLogTail &&
		c.AppIDLabelKey != "" && c.DeploymentIDLabelKey != "" && c.MaxItems > 0 && c.MaxResponseBytes > 0 && c.DefaultLogTail > 0 && c.MaxLogTail >= c.DefaultLogTail
}
