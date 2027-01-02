/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MODULE (V.3 role 15, G-11, X-05, H-86)

 1. Role:
    - Assembles the Loki and Tempo adapters, the monitoring connections, the services and the routers; returns the kernel.Module surface.
 2. Invariants:
    - No business logic and no lifecycles; the only persistence is the tenant monitoring connections, telemetry lives in the sources.
    - Starting enabled with any owner-declared value missing is a startup error that names every missing key.
    - HTTP clients arrive by injection, one per store, so a slow store cannot exhaust the other (I-92).
    - The kill switch starts from configuration and is flipped at runtime with SetEnabled; off answers 503 on every route.
    - Zero inline comments below this header.
*/
package centralizedobservability

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"k8s.io/client-go/kubernetes"

	restv1 "internal-developer-platform/src/features/centralized-observability/internal/api/rest/v1"
	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/features/centralized-observability/internal/service"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/messaging"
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
	Resilience       resilience.ResilienceConfig

	DB                    *sql.DB
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	ConnectionSecrets     ports.ConnectionSecretStore
	ConnectionAudit       ports.ConnectionAuditor
	CloudSessions         CloudSessionBridge

	Servers           ports.ServerDirectory
	Changes           ports.ChangeHistory
	Retention         ports.RetentionPlanner
	ApplicationChecks ports.ApplicationCheckSource
	Thresholds        ports.LatencyThresholdSource
}

type MeshLimits = contracts.MeshLimits

type MeshDeps struct {
	Kubernetes     kubernetes.Interface
	ClusterIDs     []string
	TenantLabelKey string
	Limits         func(context.Context) (MeshLimits, error)
}

type CentralizedObservabilityModule struct {
	svc    *service.ObservabilityService
	router *restv1.ObservabilityRouter
	kill   *contracts.KillSwitch
	mesh   *service.MeshObservabilityService

	connectionRouter *restv1.ConnectionRouter
	monitoringRouter *restv1.MonitoringRouter

	operations *restv1.OperationsHandler
	db         *sql.DB
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) (*CentralizedObservabilityModule, error) {
	cfg := deps.Config
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", contracts.FeatureName, err)
	}
	if err := checkInjected(deps, cfg.Enabled); err != nil {
		return nil, err
	}
	opts := tenantAware(deps)
	svc := service.NewObservabilityService(
		adapters.NewLokiAdapter(cfg.LokiURL, orDefault(deps.LokiClient, cfg), opts),
		adapters.NewTempoAdapter(cfg.TempoURL, orDefault(deps.TempoClient, cfg), opts),
		cfg.Bounds(),
	)
	configurePromAndBridges(svc, cfg, deps, opts)
	kill := contracts.NewKillSwitch(cfg.Enabled)
	meshSvc := buildMesh(svc, deps, opts)
	router := restv1.NewObservabilityRouter(restv1.NewMeshObservabilityHandler(meshSvc, restv1.NewObservabilityHandler(svc, cfg.Limits())), deps.RBACMiddleware, kill)
	connections, connectionRouter, err := buildConnections(deps, kill)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", contracts.FeatureName, err)
	}
	monitoringRouter, monitor := buildMonitoring(deps, connections, deps.CloudSessions, kill)
	module := &CentralizedObservabilityModule{svc: svc, router: router, kill: kill, mesh: meshSvc, connectionRouter: connectionRouter,
		monitoringRouter: monitoringRouter, db: deps.DB}
	if deps.DB != nil {
		attachOperations(module, deps, monitor)
	}
	return module, nil
}

func buildMesh(svc *service.ObservabilityService, deps ModuleDeps, opts adapters.VendorOptions) *service.MeshObservabilityService {
	cfg := deps.Config
	return service.NewMeshObservabilityService(service.MeshPorts{
		Metrics: adapters.NewMeshPrometheusAdapter(cfg.PrometheusURL, orDefault(deps.PrometheusClient, cfg), opts),
		Traces:  adapters.NewTempoAdapter(cfg.TempoURL, orDefault(deps.TempoClient, cfg), opts),
		Cluster: adapters.NewMeshNamespaceAdapter(deps.Mesh.Kubernetes, deps.Mesh.TenantLabelKey, opts),
		Limits:  deps.Mesh.Limits,
	}, svc, contracts.MeshSettings{
		ClusterIDs:         deps.Mesh.ClusterIDs,
		DefaultStepSeconds: cfg.DefaultStepSeconds, MaxStepSeconds: cfg.MaxStepSeconds,
	})
}

func (m *CentralizedObservabilityModule) TrafficSample(ctx context.Context, tenantID, clusterID, namespace, host string) (float64, float64, error) {
	name, namespace := rules.HostService(host, namespace)
	limits, err := m.mesh.Limits(ctx)
	if err != nil {
		return 0, 0, err
	}
	now, window := time.Now().UTC(), limits.SampleWindow
	sample, err := m.mesh.TrafficSample(ctx,
		ports.MeshScope{TenantID: tenantID, ClusterID: clusterID, Namespaces: []string{namespace}, ServiceName: name},
		ports.MeshWindow{From: now.Add(-window), To: now, Step: window, Rate: window})
	return sample.ErrorRatio, sample.P99LatencyMs, err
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

// PrometheusAddress is the address the tenant saved in the portal, empty when none.
func (m *CentralizedObservabilityModule) PrometheusAddress(ctx context.Context, tenantID string) (string, error) {
	if m == nil || m.db == nil {
		return "", nil
	}
	addresses, err := adapters.NewOperationsPostgresAdapter(m.db).TelemetryAddresses(ctx, tenantID)
	if err != nil || addresses.PrometheusURL == nil {
		return "", err
	}
	return *addresses.PrometheusURL, nil
}

func (m *CentralizedObservabilityModule) SetEnabled(enabled bool) { m.kill.Set(enabled) }

func (m *CentralizedObservabilityModule) Enabled() bool { return m.kill.Enabled() }

func (m *CentralizedObservabilityModule) Name() string { return contracts.FeatureName }

func (m *CentralizedObservabilityModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
	m.connectionRouter.RegisterRoutes(mux)
	m.monitoringRouter.RegisterRoutes(mux)
	m.monitoringRouter.RegisterTelemetryRoutes(mux)
	if m.operations != nil {
		m.monitoringRouter.RegisterOperationsRoutes(mux, m.operations)
	}
}

func (m *CentralizedObservabilityModule) EventHandlers() []kernel.EventHandler { return nil }

func (m *CentralizedObservabilityModule) Lifecycles() []kernel.Lifecycle { return m.lifecycles }

func (m *CentralizedObservabilityModule) Provides() []string { return nil }

func buildMonitoring(deps ModuleDeps, resolver ports.ConnectionResolver, sessions CloudSessionBridge, kill *contracts.KillSwitch) (*restv1.MonitoringRouter, *service.MonitoringService) {
	cfg := deps.Config
	opts := adapters.VendorOptions{Timeout: cfg.RequestTimeout, MaxBytes: cfg.MaxResponseBytes, Resilience: deps.Resilience}
	privateRanges, _ := rules.PrivateRanges(cfg.AllowedPrivateCIDRs)
	svc := service.NewMonitoringService(service.MonitoringDeps{
		Flows:    adapters.NewHubbleFlowAdapter(resilience.NewGuardedDialer(privateRanges), opts),
		Resolver: resolver, Upstream: adapters.NewMonitoringAdapter(resolver, opts),
		Acks: adapters.NewAlertAckPostgresAdapter(deps.DB), Limits: cfg.Limits(), Credentials: sessions, Audit: deps.ConnectionAudit,
		Clouds: map[string]ports.CloudMonitoring{
			contracts.CloudProviderAWS: adapters.NewAWSMonitoringAdapter(opts),
			contracts.CloudProviderGCP: adapters.NewGCPMonitoringAdapter(opts),
		},
	})
	return restv1.NewMonitoringRouter(restv1.MonitoringRouterDeps{
		Service: svc, RBAC: deps.RBACMiddleware, Idempotency: deps.IdempotencyMiddleware, Kill: kill,
	}), svc
}

func checkInjected(deps ModuleDeps, enabled bool) error {
	if enabled && (deps.LokiClient == nil || deps.TempoClient == nil) {
		return fmt.Errorf("%s: store HTTP clients must be injected", contracts.FeatureName)
	}
	if deps.DB != nil && deps.Thresholds == nil {
		return fmt.Errorf("%s: SLO latency threshold source must be injected", contracts.FeatureName)
	}
	if enabled && (deps.DB == nil || deps.ConnectionSecrets == nil || deps.ConnectionAudit == nil) {
		return fmt.Errorf("%s: database, secret store and audit recorder must be injected", contracts.FeatureName)
	}
	return nil
}

func attachOperations(module *CentralizedObservabilityModule, deps ModuleDeps, monitor *service.MonitoringService) {
	operations := service.NewOperationsService(service.OperationsDeps{
		Store: adapters.NewOperationsPostgresAdapter(deps.DB), Monitor: monitor, Audit: deps.ConnectionAudit,
		Servers: deps.Servers, Changes: deps.Changes, Planner: deps.Retention, AppChecks: deps.ApplicationChecks,
		Thresholds: deps.Thresholds, Secrets: deps.ConnectionSecrets,
		Regions:  adapters.NewRegionProbeAdapter(resilience.NewGuardedHTTPClient(deps.Config.RequestTimeout, deps.Config.AllowedPrivateCIDRs), deps.Config.MaxResponseBytes),
		Settings: deps.Config.Operations,
	})
	module.operations = restv1.NewOperationsHandler(operations)
	module.operations.AllowPrivateRanges(deps.Config.AllowedPrivateCIDRs)
	module.lifecycles = []kernel.Lifecycle{auditRelay(deps)}
	if interval := operations.Settings().WorkerInterval; interval > 0 {
		adoption := db.NewExclusive(deps.DB, "centralized-observability.operations.adopt")
		module.lifecycles = append(module.lifecycles, lifecycle.NewOperationsLifecycle(operations.RunDue, operations.Maintain, adoption, module.kill.Enabled, interval))
	}
}

func auditRelay(deps ModuleDeps) kernel.Lifecycle {
	return messaging.NewOutboxRelay(deps.DB, adapters.NewAuditSink(deps.ConnectionAudit), messaging.Outbox{
		Source: contracts.FeatureName, ReadScope: queries.AuditRelayReadScope, Select: queries.AuditRelaySelect,
		ResetScope: queries.AuditRelayResetScope, TenantScope: queries.AuditRelayTenantScope, Mark: queries.AuditRelayMark, Fail: queries.AuditRelayFail,
	})
}

func buildConnections(deps ModuleDeps, kill *contracts.KillSwitch) (*service.ConnectionService, *restv1.ConnectionRouter, error) {
	privateRanges, err := rules.PrivateRanges(deps.Config.AllowedPrivateCIDRs)
	if err != nil {
		return nil, nil, err
	}
	connections := service.NewConnectionService(adapters.NewConnectionPostgresAdapter(deps.DB), deps.ConnectionSecrets, deps.ConnectionAudit,
		resilience.NewGuardedHTTPClient(deps.Config.RequestTimeout, privateRanges))
	router := restv1.NewConnectionRouter(restv1.NewConnectionHandler(connections), deps.RBACMiddleware, deps.IdempotencyMiddleware, kill)
	return connections, router, nil
}

// tenantAware makes the telemetry adapters prefer the address the caller's tenant typed.
func tenantAware(deps ModuleDeps) adapters.VendorOptions {
	cfg := deps.Config
	opts := adapters.VendorOptions{Timeout: cfg.RequestTimeout, MaxBytes: cfg.MaxResponseBytes, Resilience: deps.Resilience}
	if deps.DB == nil {
		return opts
	}
	store := adapters.NewOperationsPostgresAdapter(deps.DB)
	opts.Guarded = resilience.NewEndpointHTTPClient(cfg.RequestTimeout, cfg.AllowedPrivateCIDRs)
	opts.Tenant = func(ctx context.Context, tenantID, vendor string) (string, error) {
		addresses, err := store.TelemetryAddresses(ctx, tenantID)
		return adapters.TenantAddress(addresses, vendor), err
	}
	return opts
}
