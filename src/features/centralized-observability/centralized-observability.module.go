/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MODULE (V.3 role 15, G-11, X-05, H-86)

 1. Role:
    - Assembles the Loki and Tempo adapters, the service and the router; returns the kernel.Module surface.
 2. Invariants:
    - No business logic, no lifecycles, no persistence of its own: telemetry lives in Loki and Tempo.
    - Starting enabled with any owner-declared value missing is a startup error that names every missing key.
    - HTTP clients arrive by injection, one per store, so a slow store cannot exhaust the other (I-92).
    - The kill switch starts from configuration and is flipped at runtime with SetEnabled; off answers 503 on every route.
    - Zero inline comments below this header.
*/
package centralizedobservability

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"k8s.io/client-go/kubernetes"

	restv1 "internal-developer-platform/src/features/centralized-observability/internal/api/rest/v1"
	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	Config           Config
	RBACMiddleware   *middleware.RBACMiddleware
	LokiClient       *http.Client
	TempoClient      *http.Client
	PrometheusClient *http.Client
	AppLookup        ObsAppLookupBridge
	DockerMetrics    DockerHostMetricsBridge
	Mesh             MeshDeps
}

type MeshDeps struct {
	Kubernetes     kubernetes.Interface
	ClusterIDs     []string
	TenantLabelKey string
	MaxWindow      time.Duration
	MaxItems       int
}

type CentralizedObservabilityModule struct {
	svc    *service.ObservabilityService
	router *restv1.ObservabilityRouter
	kill   *contracts.KillSwitch
}

func BuildModule(deps ModuleDeps) (*CentralizedObservabilityModule, error) {
	cfg := deps.Config
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", contracts.FeatureName, err)
	}
	if cfg.Enabled && (deps.LokiClient == nil || deps.TempoClient == nil) {
		return nil, fmt.Errorf("%s: store HTTP clients must be injected", contracts.FeatureName)
	}
	opts := adapters.VendorOptions{Timeout: cfg.RequestTimeout, MaxBytes: cfg.MaxResponseBytes}
	svc := service.NewObservabilityService(
		adapters.NewLokiAdapter(cfg.LokiURL, orDefault(deps.LokiClient, cfg), opts),
		adapters.NewTempoAdapter(cfg.TempoURL, orDefault(deps.TempoClient, cfg), opts),
		cfg.Bounds(),
	)
	configurePromAndBridges(svc, cfg, deps, opts)
	kill := contracts.NewKillSwitch(cfg.Enabled)
	handler := restv1.NewObservabilityHandler(svc, cfg.Limits())
	mesh := buildMesh(svc, handler, deps, opts)
	return &CentralizedObservabilityModule{svc: svc, router: restv1.NewObservabilityRouter(mesh, deps.RBACMiddleware, kill), kill: kill}, nil
}

func buildMesh(svc *service.ObservabilityService, base *restv1.ObservabilityHandler, deps ModuleDeps, opts adapters.VendorOptions) *restv1.MeshObservabilityHandler {
	cfg := deps.Config
	mesh := service.NewMeshObservabilityService(service.MeshPorts{
		Metrics: adapters.NewPrometheusAdapter(cfg.PrometheusURL, orDefault(deps.PrometheusClient, cfg), opts),
		Traces:  adapters.NewTempoAdapter(cfg.TempoURL, orDefault(deps.TempoClient, cfg), opts),
		Cluster: adapters.NewMeshNamespaceAdapter(deps.Mesh.Kubernetes, deps.Mesh.TenantLabelKey, cfg.RequestTimeout),
	}, svc, contracts.MeshSettings{
		ClusterIDs: deps.Mesh.ClusterIDs, MaxWindow: deps.Mesh.MaxWindow, MaxItems: deps.Mesh.MaxItems,
		DefaultStepSeconds: cfg.DefaultStepSeconds, MaxStepSeconds: cfg.MaxStepSeconds,
	})
	return restv1.NewMeshObservabilityHandler(mesh, base)
}

func configurePromAndBridges(svc *service.ObservabilityService, cfg Config, deps ModuleDeps, opts adapters.VendorOptions) {
	var prom ports.MetricsAlertStore
	if cfg.PrometheusURL != "" || deps.PrometheusClient != nil {
		prom = adapters.NewPrometheusAdapter(cfg.PrometheusURL, orDefault(deps.PrometheusClient, cfg), opts)
	}
	var dockerBridge ports.DockerHostMetricsPort
	if deps.DockerMetrics != nil {
		dockerBridge = &dockerMetricsAdapter{b: deps.DockerMetrics}
	}
	svc.ConfigureAppObservability(prom, deps.AppLookup, dockerBridge, cfg.Limits())
}

func (m *CentralizedObservabilityModule) SetAppLookupBridge(b ObsAppLookupBridge) {
	m.svc.SetObsAppLookup(b)
}

func (m *CentralizedObservabilityModule) SetDockerMetricsBridge(b DockerHostMetricsBridge) {
	if b == nil {
		m.svc.SetDockerHostMetrics(nil)
		return
	}
	m.svc.SetDockerHostMetrics(&dockerMetricsAdapter{b: b})
}

type dockerMetricsAdapter struct{ b DockerHostMetricsBridge }

func (d *dockerMetricsAdapter) GetDockerHostStats(ctx context.Context, tenantID, hostID string) ([]contracts.MetricSeries, error) {
	in, err := d.b.GetDockerHostStats(ctx, tenantID, hostID)
	if err != nil {
		return nil, err
	}
	out := make([]contracts.MetricSeries, 0, len(in))
	for _, s := range in {
		out = append(out, contracts.MetricSeries{Name: s.Name, Unit: s.Unit, Points: convertMetricPts(s.Points)})
	}
	return out, nil
}

func convertMetricPts(in []DockerMetricPoint) []contracts.MetricPoint {
	out := make([]contracts.MetricPoint, 0, len(in))
	for _, p := range in {
		out = append(out, contracts.MetricPoint{Timestamp: p.Timestamp, Value: p.Value})
	}
	return out
}

func orDefault(client *http.Client, cfg Config) *http.Client {
	if client == nil {
		return resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout})
	}
	return client
}

func (m *CentralizedObservabilityModule) SetEnabled(enabled bool) { m.kill.Set(enabled) }

func (m *CentralizedObservabilityModule) Enabled() bool { return m.kill.Enabled() }

func (m *CentralizedObservabilityModule) Name() string { return contracts.FeatureName }

func (m *CentralizedObservabilityModule) Routes() []kernel.Route { return m.router.KernelRoutes() }

func (m *CentralizedObservabilityModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *CentralizedObservabilityModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *CentralizedObservabilityModule) Lifecycles() []kernel.Lifecycle { return nil }

func (m *CentralizedObservabilityModule) Provides() []string { return nil }
