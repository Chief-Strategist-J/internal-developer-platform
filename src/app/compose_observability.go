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
	"database/sql"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	serverdeployment "internal-developer-platform/src/features/server-deployment"
	"net/http"
	"time"

	"internal-developer-platform/src/app/bridges"
	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	"internal-developer-platform/src/features/mesh"
	slomanagement "internal-developer-platform/src/features/slo-management"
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
		AllowedPrivateCIDRs: c.AllowedPrivateCIDRs,
		Operations: centralizedobservability.OperationsSettings{
			WorkerInterval: seconds(c.WorkerIntervalSeconds), WorkerBatch: c.WorkerBatch, WorkerLease: seconds(c.WorkerLeaseSeconds),
			TailInterval: seconds(c.TailIntervalSeconds), ResultRetention: time.Duration(c.ResultRetentionHours) * time.Hour,
			SaturationPercent: c.SaturationPercent, ErrorRateFactor: c.ErrorRateFactor,
			StatusWindow: seconds(c.StatusWindowSeconds),
			Overview: centralizedobservability.OverviewDefaults{HostAlertPercent: c.HostAlertPercent, HostTopN: c.HostTopN,
				RegionDegradedPercent: c.RegionDegradedPercent, UptimeDays: c.UptimeDays, UptimeDownSeconds: c.UptimeDownSeconds},
		},
	}
}

func buildObservabilityModule(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	conf := observabilityConfig(cfg.CentralizedObservability)
	client := func() *http.Client {
		return resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: conf.RequestTimeout, BlockRedirects: true})
	}
	conf.PrometheusURL = cmp.Or(conf.PrometheusURL, cfg.Observability.PrometheusURL)
	var err error
	out.ObservabilityModule, err = centralizedobservability.BuildModule(centralizedobservability.ModuleDeps{
		Config: conf, RBACMiddleware: mw.rbacMW, LokiClient: client(), TempoClient: client(),
		DB: db, IdempotencyMiddleware: mw.idempMW,
		Thresholds:        bridges.NewObservabilitySLOBridge(func() *slomanagement.SLOManagementModule { return out.SLOManagementModule }, conf.RequestTimeout),
		Servers:           bridges.NewObservabilityServerBridge(func() *serverdeployment.ServerDeploymentModule { return out.ServerDeploymentModule }, conf.RequestTimeout),
		ApplicationChecks: bridges.NewObservabilityServerBridge(func() *serverdeployment.ServerDeploymentModule { return out.ServerDeploymentModule }, conf.RequestTimeout),
		Retention:         bridges.NewObservabilityServerBridge(func() *serverdeployment.ServerDeploymentModule { return out.ServerDeploymentModule }, conf.RequestTimeout),
		Changes:           bridges.NewObservabilityChangeBridge(func() *deploymentorchestrator.DeploymentOrchestratorModule { return out.OrchestratorModule }, conf.RequestTimeout),
		ConnectionSecrets: bridges.NewObservabilitySecretsBridge(out.SecretsModule.Secrets(), conf.RequestTimeout),
		ConnectionAudit:   bridges.NewObservabilityAuditBridge(out.AuditTrailModule, conf.RequestTimeout),
		CloudSessions:     bridges.NewObservabilityCloudSessionBridge(func() *infrastructureascode.InfrastructureAsCodeModule { return out.InfrastructureAsCodeModule }),
		Mesh: centralizedobservability.MeshDeps{
			Kubernetes: resolveLocalKubeClientset(cfg, mw.resCfg), ClusterIDs: cfg.Mesh.ClusterIDs,
			TenantLabelKey: cfg.Kubernetes.ClusterInfo.TenantLabelKey,
			Limits:         bridges.NewObservabilityMeshLimits(func() *mesh.MeshModule { return out.MeshModule }),
		},
	})
	return err
}
