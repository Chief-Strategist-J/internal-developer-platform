/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COMPOSITION OF CENTRALIZED OBSERVABILITY (L-02, H-86, I-15)

 1. Role:
    - Maps the centralized_observability configuration section to the feature configuration and builds the module with one injected HTTP client per store.
 2. Invariants:
    - A value left unset in configuration stays zero here; the module refuses to start enabled until the owner declares it.
    - Zero inline comments below this header.
*/
package app

import (
	"cmp"
	"net/http"
	"time"

	"internal-developer-platform/src/app/bridges"
	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	"internal-developer-platform/src/features/mesh"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
)

func observabilityConfig(c config.CentralizedObservabilityConfig) centralizedobservability.Config {
	seconds := func(n int) time.Duration { return time.Duration(n) * time.Second }
	return centralizedobservability.Config{
		Enabled: c.Enabled != nil && *c.Enabled, LokiURL: c.LokiURL, TempoURL: c.TempoURL, PrometheusURL: c.PrometheusURL,
		RequestTimeout: seconds(c.RequestTimeoutSeconds), MaxResponseBytes: int64(c.MaxResponseBytes),
		DefaultLookback: seconds(c.DefaultLookbackSeconds), MaxLookback: seconds(c.MaxLookbackSeconds),
		MaxSearchLength: c.MaxSearchLength, MaxServiceLength: c.MaxServiceLength,
		MaxSpans: c.MaxSpans, MaxAttributesPerSpan: c.MaxAttributesPerSpan,
		MaxAttributeValueBytes: c.MaxAttributeValueBytes, MaxBottlenecks: c.MaxBottlenecks,
		DefaultStepSeconds: c.DefaultStepSeconds, MaxStepSeconds: c.MaxStepSeconds, DefaultAppLogLimit: c.DefaultAppLogLimit,
	}
}

func buildObservabilityModule(cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	conf := observabilityConfig(cfg.CentralizedObservability)
	client := func() *http.Client {
		return resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: conf.RequestTimeout, BlockRedirects: true})
	}
	conf.PrometheusURL = cmp.Or(conf.PrometheusURL, cfg.Observability.PrometheusURL)
	var err error
	out.ObservabilityModule, err = centralizedobservability.BuildModule(centralizedobservability.ModuleDeps{
		Config: conf, RBACMiddleware: mw.rbacMW, LokiClient: client(), TempoClient: client(),
		Mesh: centralizedobservability.MeshDeps{
			Kubernetes: resolveLocalKubeClientset(cfg, mw.resCfg), ClusterIDs: cfg.Mesh.ClusterIDs,
			TenantLabelKey: cfg.Kubernetes.ClusterInfo.TenantLabelKey,
			Limits:         bridges.NewObservabilityMeshLimits(func() *mesh.MeshModule { return out.MeshModule }),
		},
	})
	return err
}
