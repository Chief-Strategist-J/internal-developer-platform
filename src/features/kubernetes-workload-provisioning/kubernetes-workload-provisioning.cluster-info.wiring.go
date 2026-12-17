package kubernetesworkloadprovisioning

import (
	"context"
	"time"

	restv1 "internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/shared/kernel"
)

type clusterCatalogPortAdapter struct {
	bridge ClusterCatalogBridge
}

func (a *clusterCatalogPortAdapter) GetRegisteredCluster(ctx context.Context, clusterID string) (*ports.RegisteredClusterInfo, error) {
	reg, err := a.bridge.GetRegisteredCluster(ctx, clusterID)
	if err != nil || reg == nil {
		return nil, err
	}
	return &ports.RegisteredClusterInfo{
		ClusterID: reg.ClusterID, ProjectID: reg.ProjectID, Location: reg.Location,
		Status: reg.Status, Version: reg.Version, CreatedAt: reg.CreatedAt, UpdatedAt: reg.UpdatedAt,
	}, nil
}

func (a *clusterCatalogPortAdapter) UnregisterCluster(ctx context.Context, clusterID string) error {
	return a.bridge.UnregisterCluster(ctx, clusterID)
}

func buildClusterInfoRouter(deps ModuleDeps) *restv1.ClusterInfoRouter {
	if deps.Config == nil {
		return nil
	}
	params := clusterInfoParams(deps.Config)
	client, err := kubernetes.NewKubernetesClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, deps.Config.Kubernetes.Endpoint, deps.ResilienceCfg)
	if err != nil {
		client = nil
	}
	adapter := adapters.NewClusterInfoAdapter(client, params)
	svc := service.NewClusterInfoService(adapter, adapter, adapters.NewLogClusterAuditAdapter(), params)
	if deps.DB != nil {
		store := adapters.NewPostgresClusterMetadataAdapter(deps.DB)
		svc.WithMetadataPort(store).WithEventPort(store)
	}
	if deps.ClusterCatalog != nil {
		svc.WithCatalogPort(&clusterCatalogPortAdapter{bridge: deps.ClusterCatalog})
	}
	return restv1.NewClusterInfoRouter(restv1.NewClusterInfoHandler(svc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
}

func clusterInfoParams(cfg *config.AppConfig) contracts.ClusterInfoParams {
	if cfg == nil {
		return contracts.ClusterInfoParams{}
	}
	c := cfg.Kubernetes.ClusterInfo
	return contracts.ClusterInfoParams{
		Enabled:             clusterInfoComplete(c),
		Timeout:             time.Duration(c.TimeoutSeconds) * time.Second,
		MaxItems:            c.MaxItems,
		CacheTTL:            time.Duration(c.CacheTTLSeconds) * time.Second,
		CacheMaxEntries:     c.CacheMaxEntries,
		EventMessageMaxLen:  c.EventMessageMaxLen,
		LabelValueMaxLen:    c.LabelValueMaxLen,
		TenantLabelKey:      c.TenantLabelKey,
		LegacyTenantLabel:   c.LegacyTenantLabel,
		DefaultQuotaPreset:  c.DefaultQuotaPreset,
		MaxNamespaces:       c.MaxNamespaces,
		ListConcurrency:     c.ListConcurrency,
		PartialCacheTTL:     time.Duration(c.PartialCacheTTLSec) * time.Second,
		EventMaxPages:       c.EventMaxPages,
		ProtectedNames:      c.ProtectedNames,
		AppNameLabelKey:     c.AppNameLabelKey,
		DeployRunAnnotation: c.DeployRunAnnotation,
		QuotaName:           c.QuotaName,
		PVCMaxGi:            c.PVCMaxGi,
		AccessModes:         c.AccessModes,
		ProtectedPrefixes:   c.ProtectedPrefixes,
		QuotaPresets:        validPresets(c.QuotaPresets),
	}
}

func clusterInfoComplete(c config.ClusterInfoConfig) bool {
	return c.Enabled && c.TimeoutSeconds > 0 && c.MaxItems > 0 && c.CacheMaxEntries > 0 &&
		c.TenantLabelKey != "" && c.AppNameLabelKey != "" && c.QuotaName != "" && c.PVCMaxGi > 0 &&
		c.ListConcurrency > 0 && c.EventMaxPages > 0 && c.MaxNamespaces > 0 && c.DefaultQuotaPreset != ""
}

func validPresets(in map[string]config.ClusterQuotaPreset) map[string]contracts.ClusterQuotaPreset {
	out := map[string]contracts.ClusterQuotaPreset{}
	for name, p := range in {
		preset := contracts.ClusterQuotaPreset{
			CPU: p.CPU, Memory: p.Memory, Pods: p.Pods, PersistentVolumeClaim: p.PersistentVolumeClaim,
			RequestsStorage: p.RequestsStorage, LoadBalancers: p.LoadBalancers, EphemeralStorage: p.EphemeralStorage,
		}
		if rules.ClusterValidateQuotaPreset(preset) {
			out[name] = preset
		}
	}
	return out
}

func clusterRelayLifecycles(deps ModuleDeps) []kernel.Lifecycle {
	if deps.DB == nil || deps.Broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(deps.DB, deps.Broker, messaging.Outbox{
		Source: contracts.ClusterEventSource, ReadScope: queries.ClusterRelayReadScope, Select: queries.ClusterRelaySelect,
		ResetScope: queries.ClusterRelayResetScope, TenantScope: queries.ClusterRelayTenantScope, Mark: queries.ClusterRelayMark,
	})}
}
