package kubernetesworkloadprovisioning

import (
	"time"

	restv1 "internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/config"
)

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
