/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK MODULE COMPOSITION ROOT (V.3 role 15, L-02, G-11)

1. Purpose:
   - Assembles AutomatedRollbackService, PostgreSQL/memory repository, control-plane or fail-closed adapters,
     and REST v1 router implementing kernel.Module.
2. Invariants:
   - Zero goroutines, tickers, or connections started inside BuildModule (G-11).
   - Zero inline comments below this header.
*/

package automatedrollback

import (
	"context"
	"database/sql"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"

	restv1 "internal-developer-platform/src/features/automated-rollback/internal/api/rest/v1"
	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
	"internal-developer-platform/src/features/automated-rollback/internal/service"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	Publisher             EventPublisher
	DeployHistory         DeployHistoryBridge
}

type AutomatedRollbackModule struct {
	svc        *service.AutomatedRollbackService
	router     *restv1.AutomatedRollbackRouter
	routes     []kernel.Route
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *AutomatedRollbackModule {
	repo := resolveRepository(deps.DB)
	cp := resolveControlPlanePorts(deps.Config)
	sdeps := service.ServiceDeps{
		Repo: repo, Rollout: cp.rollout, GitOps: cp.gitops, GitRevert: cp.gitrev, Signals: cp.signals,
		ForensicPods: cp.forensicPods, ForensicTelemetry: cp.telemetry, ForensicStore: cp.store, Peers: cp.peers, Flags: cp.flags, Probe: cp.probe, Notifier: cp.notifier,
		Policy: policyFromConfig(deps.Config),
	}
	applySettingsDeps(&sdeps, deps.Config)
	sdeps.Publisher = deps.Publisher
	sdeps.DeployHistory = newDeployHistoryPort(deps.DeployHistory)
	svc := service.NewAutomatedRollbackService(sdeps)
	handler := restv1.NewAutomatedRollbackHandler(svc)
	router := restv1.NewAutomatedRollbackRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &AutomatedRollbackModule{svc: svc, router: router, routes: router.KernelRoutes(), lifecycles: buildLifecycles(svc, deps.Config, deps.DB)}
}

func buildLifecycles(svc *service.AutomatedRollbackService, cfg *config.AppConfig, pool *sql.DB) []kernel.Lifecycle {
	var out []kernel.Lifecycle
	if cfg == nil {
		return out
	}
	rb := cfg.Rollback
	if rb.QuarantineReapSeconds > 0 && rb.KubernetesTimeoutSeconds > 0 {
		out = append(out, lifecycle.NewQuarantineReaperLifecycle(svc, seconds(rb.QuarantineReapSeconds), seconds(rb.KubernetesTimeoutSeconds)))
	}
	out = append(out, outboxLifecycles(svc, cfg, pool)...)
	return out
}

func resolveRepository(dbPool *sql.DB) ports.RepositoryPort {
	return adapters.NewPostgresRepositoryAdapter(dbPool)
}

func seconds(n int) time.Duration {
	return time.Duration(n) * time.Second
}

func policyFromConfig(cfg *config.AppConfig) contracts.RollbackPolicyConfig {
	if cfg == nil {
		return contracts.RollbackPolicyConfig{}
	}
	rb := cfg.Rollback
	return contracts.RollbackPolicyConfig{
		ErrDelta: rb.ErrDelta, LatRatio: rb.LatRatio, MinSample: rb.MinSample, ConsecutiveErrMax: rb.ConsecutiveErrMax,
		DrainDuration: seconds(rb.DrainSeconds), QuarantineTTL: seconds(rb.QuarantineSeconds),
		GitSyncWindow: seconds(rb.GitSyncSeconds), BreakerWindow: seconds(rb.BreakerWindowSeconds),
		MaxPerWindow: rb.MaxPerWindow, RollbackWindow: rb.RollbackWindow, InconclusiveMax: seconds(rb.InconclusiveMaxSeconds),
		PeerErrThreshold: rb.PeerErrThreshold, PeerMinDegraded: rb.PeerMinDegraded,
		SLOTarget: rb.SLO.Target, SLOShortWindow: seconds(rb.SLO.ShortWindowSeconds), SLOLongWindow: seconds(rb.SLO.LongWindowSeconds),
		SLOFastBurn: rb.SLO.FastBurn, SLOSlowBurn: rb.SLO.SlowBurn, SLOSegments: rb.SLO.Segments, Soak: seconds(rb.SoakSeconds),
		ProbeThreshold: rb.Probe.SuccessThreshold, FirstDeployRole: rb.FirstDeploy.ApproverRole, FirstDeployWait: seconds(rb.FirstDeploy.ApprovalTimeoutSeconds),
		CorrelationWindow: seconds(rb.Correlation.WindowSeconds), CorrelationMin: rb.Correlation.MinServices,
		SaturationMax: rb.SaturationMax, ScaleDownDelay: seconds(rb.AbortScaleDownDelaySecs),
	}
}

type controlPlane struct {
	rollout      ports.RolloutPort
	gitops       ports.GitOpsPort
	gitrev       ports.GitRevertPort
	signals      ports.SignalsPort
	forensicPods ports.ForensicPodPort
	telemetry    ports.ForensicTelemetryPort
	store        ports.ForensicStorePort
	peers        ports.PeerSignalsPort
	flags        ports.FeatureFlagPort
	probe        ports.ProbePort
	notifier     ports.NotifierPort
}

func failClosedControlPlane(reason string) controlPlane {
	fc := adapters.NewFailClosedAdapter(reason)
	return controlPlane{rollout: fc, gitops: fc, gitrev: fc, signals: fc, forensicPods: fc, telemetry: fc, store: fc, peers: fc, flags: fc}
}

func resolveControlPlanePorts(cfg *config.AppConfig) controlPlane {
	if cfg != nil && cfg.FeatureFlags.EnableCanaryRollouts {
		dyn, kube, err := buildKubeClients(cfg.Kubernetes.KubeconfigPath, cfg.Kubernetes.Endpoint)
		if err == nil {
			return resolveLivePorts(cfg, dyn, kube)
		}
		return failClosedControlPlane("automated-rollback kubernetes client unavailable: fail-closed: " + err.Error())
	}
	return failClosedControlPlane("automated-rollback disabled in configuration: fail-closed")
}

func resolveLivePorts(cfg *config.AppConfig, dyn dynamic.Interface, kube kubernetes.Interface) controlPlane {
	rb := cfg.Rollback
	signals := resolveSignalsPort(cfg.Observability.PrometheusURL, rb)
	peers, _ := signals.(ports.PeerSignalsPort)
	return controlPlane{
		rollout:      resolveRolloutPort(dyn, rb.Namespace, seconds(rb.DrainSeconds)),
		gitops:       resolveGitOpsPort(cfg.ArgoCD, rb.ArgoCDTimeoutSeconds),
		gitrev:       resolveGitRevertPort(cfg.GitRevert, rb.GitRevertTimeoutSeconds),
		signals:      signals,
		forensicPods: resolveForensicPodPort(dyn, kube, rb),
		telemetry:    resolveForensicTelemetryPort(rb.Forensics),
		store:        resolveForensicStorePort(rb.Forensics, cfg.GCP.OAuthAccessToken),
		peers:        peers,
		flags:        resolveFeatureFlagPort(rb.FeatureFlags),
		probe:        resolveProbePort(rb.Probe),
		notifier:     resolveNotifierPort(rb.Notify),
	}
}

func resolveForensicPodPort(dyn dynamic.Interface, kube kubernetes.Interface, rb config.RollbackConfig) ports.ForensicPodPort {
	if kube == nil || rb.Forensics.LogTailLines <= 0 || rb.KubernetesTimeoutSeconds <= 0 {
		return unconfiguredPort("forensic pod access, log_tail_lines or kubernetes_timeout_seconds")
	}
	return adapters.NewK8sForensicPodAdapter(dyn, kube, rb.Namespace, rb.Forensics.LogTailLines, seconds(rb.KubernetesTimeoutSeconds))
}

func resolveForensicTelemetryPort(f config.ForensicsConfig) ports.ForensicTelemetryPort {
	if strings.TrimSpace(f.TempoURL) == "" || f.PprofPort <= 0 || f.ProfileSeconds <= 0 || f.TraceLookbackSeconds <= 0 || f.TimeoutSeconds <= 0 {
		return unconfiguredPort("forensic telemetry (tempo_url, pprof_port, profile_seconds, trace_lookback_seconds, timeout_seconds)")
	}
	return adapters.NewHTTPForensicTelemetryAdapter(adapters.ForensicTelemetrySettings{
		TempoURL: f.TempoURL, PprofPort: f.PprofPort, ProfileSeconds: f.ProfileSeconds,
		Lookback: seconds(f.TraceLookbackSeconds), Timeout: seconds(f.TimeoutSeconds),
	})
}

func resolveForensicStorePort(f config.ForensicsConfig, gcsToken string) ports.ForensicStorePort {
	settings := adapters.ForensicStoreSettings{
		Endpoint: f.Endpoint, Bucket: f.Bucket, Region: f.Region, AccessKey: f.AccessKey, SecretKey: f.SecretKey,
		Token: gcsToken, Timeout: seconds(f.TimeoutSeconds),
	}
	common := strings.TrimSpace(f.Endpoint) != "" && strings.TrimSpace(f.Bucket) != "" && f.TimeoutSeconds > 0
	switch {
	case common && f.Backend == contracts.ForensicBackendS3 && f.Region != "" && f.AccessKey != "" && f.SecretKey != "":
		return adapters.NewS3ForensicStoreAdapter(settings)
	case common && f.Backend == contracts.ForensicBackendGCS && gcsToken != "":
		return adapters.NewGCSForensicStoreAdapter(settings)
	default:
		return unconfiguredPort("forensic store (backend s3|gcs, endpoint, bucket, credentials, timeout_seconds)")
	}
}

func unconfiguredPort(what string) *adapters.FailClosedAdapter {
	return adapters.NewFailClosedAdapter("automated-rollback " + what + " unconfigured: fail-closed")
}

func resolveRolloutPort(dyn dynamic.Interface, namespace string, drain time.Duration) ports.RolloutPort {
	if strings.TrimSpace(namespace) == "" || drain <= 0 {
		return unconfiguredPort("rollout namespace or drain window")
	}
	return adapters.NewK8sArgoRolloutsAdapter(dyn, namespace, drain)
}

func resolveGitOpsPort(argo config.ArgoCDConfig, timeoutSeconds int) ports.GitOpsPort {
	if strings.TrimSpace(argo.Endpoint) == "" || timeoutSeconds <= 0 {
		return unconfiguredPort("argocd endpoint or timeout")
	}
	return adapters.NewHTTPArgoCDGitOpsAdapter(argo.Endpoint, argo.Token, seconds(timeoutSeconds))
}

func resolveProbePort(p config.ProbeConfig) ports.ProbePort {
	if strings.TrimSpace(p.URL) == "" || p.Count <= 0 || p.IntervalSeconds <= 0 || p.TimeoutSeconds <= 0 || p.SuccessThreshold <= 0 {
		return nil
	}
	return adapters.NewHTTPProbeAdapter(adapters.ProbeSettings{URL: p.URL, Count: p.Count, Interval: seconds(p.IntervalSeconds), Timeout: seconds(p.TimeoutSeconds)}, waitFor)
}

func waitFor(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return instrument.FromExternal(ctx.Err())
	case <-time.After(d):
		return nil
	}
}

func resolveNotifierPort(n config.NotifyConfig) ports.NotifierPort {
	if strings.TrimSpace(n.URL) == "" || strings.TrimSpace(n.RoutingKey) == "" || n.TimeoutSeconds <= 0 {
		return nil
	}
	switch strings.ToLower(n.Provider) {
	case contracts.NotifyProviderPagerDuty:
		return adapters.NewPagerDutyNotifierAdapter(n.URL, n.RoutingKey, seconds(n.TimeoutSeconds))
	case contracts.NotifyProviderWebhook:
		return adapters.NewWebhookNotifierAdapter(n.URL, n.RoutingKey, seconds(n.TimeoutSeconds))
	default:
		return nil
	}
}

func resolveFeatureFlagPort(ff config.FeatureFlagsConfig) ports.FeatureFlagPort {
	if strings.TrimSpace(ff.Endpoint) == "" || strings.TrimSpace(ff.Token) == "" || ff.TimeoutSeconds <= 0 {
		return unconfiguredPort("feature-flag provider (D-RB-FLAGS: endpoint, token, timeout_seconds)")
	}
	return adapters.NewHTTPFeatureFlagAdapter(ff.Endpoint, ff.Token, seconds(ff.TimeoutSeconds))
}

func resolveGitRevertPort(gr config.GitRevertConfig, timeoutSeconds int) ports.GitRevertPort {
	if strings.TrimSpace(gr.Endpoint) == "" || strings.TrimSpace(gr.Token) == "" || strings.TrimSpace(gr.Repository) == "" || strings.TrimSpace(gr.BaseBranch) == "" || timeoutSeconds <= 0 {
		return unconfiguredPort("git revert provider (endpoint, token, repository, base branch, timeout)")
	}
	if strings.EqualFold(gr.Provider, contracts.GitProviderGitLab) {
		return adapters.NewGitLabGitRevertAdapter(gr.Endpoint, gr.Token, gr.Repository, gr.BaseBranch, seconds(timeoutSeconds))
	}
	return adapters.NewHTTPGitRevertAdapter(gr.Endpoint, gr.Token, gr.Repository, gr.BaseBranch, seconds(timeoutSeconds))
}

func resolveSignalsPort(promURL string, rb config.RollbackConfig) ports.SignalsPort {
	timeoutSeconds := rb.PrometheusTimeoutSeconds
	if strings.TrimSpace(promURL) != "" && timeoutSeconds > 0 {
		return adapters.NewHTTPPrometheusSignalsAdapter(promURL, seconds(timeoutSeconds)).WithPeerQuery(rb.PeerErrorQuery)
	}
	return unconfiguredPort("prometheus url or timeout")
}

func buildKubeClients(kubeconfigPath, endpoint string) (dynamic.Interface, kubernetes.Interface, error) {
	restCfg, err := buildRestConfig(kubeconfigPath, endpoint)
	if err != nil {
		return nil, nil, err
	}
	dyn, err := dynamic.NewForConfig(restCfg)
	if err != nil {
		return nil, nil, err
	}
	kube, err := kubernetes.NewForConfig(restCfg)
	return dyn, kube, err
}

func buildRestConfig(kubeconfigPath, endpoint string) (*rest.Config, error) {
	if kubeconfigPath != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	}
	if endpoint != "" {
		return &rest.Config{Host: endpoint}, nil
	}
	if home := homedir.HomeDir(); home != "" {
		return clientcmd.BuildConfigFromFlags("", filepath.Join(home, ".kube", "config"))
	}
	return rest.InClusterConfig()
}

func (m *AutomatedRollbackModule) RegisterRoutes(mux *http.ServeMux) {
	m.router.RegisterRoutes(mux)
}

func (m *AutomatedRollbackModule) Name() string {
	return "automated-rollback"
}

func (m *AutomatedRollbackModule) Routes() []kernel.Route {
	return m.routes
}

func (m *AutomatedRollbackModule) Lifecycles() []kernel.Lifecycle {
	return m.lifecycles
}

type rollbackBridgeProvider struct {
	svc *service.AutomatedRollbackService
}

func (p *rollbackBridgeProvider) CheckReleaseAllowed(ctx context.Context, tenantID, serviceName, targetSHA string) (bool, string, error) {
	dec, err := p.svc.CheckFreezeGate(ctx, contracts.PreflightInput{
		TenantID: tenantID, ServiceName: serviceName, TargetSHA: targetSHA,
	})
	if err != nil {
		return false, "", err
	}
	if !dec.Allowed && len(dec.Reasons) > 0 {
		return false, dec.Reasons[0], nil
	}
	return dec.Allowed, "no active rollback freeze or open breaker", nil
}

func (m *AutomatedRollbackModule) BridgeProvider() RollbackBridgeProvider {
	return &rollbackBridgeProvider{svc: m.svc}
}

func (m *AutomatedRollbackModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *AutomatedRollbackModule) Provides() []string {
	return []string{"automated-rollback"}
}

type deployHistoryPort struct {
	bridge DeployHistoryBridge
}

func newDeployHistoryPort(bridge DeployHistoryBridge) ports.DeployHistoryPort {
	if bridge == nil {
		return nil
	}
	return &deployHistoryPort{bridge: bridge}
}

func toRunRef(run DeployRun) contracts.DeployRunRef {
	return contracts.DeployRunRef{
		RunID: run.RunID, ServiceName: run.ServiceName, Environment: run.Environment,
		ImageRepository: run.ImageRepository, ImageDigest: run.ImageDigest, CommitSHA: run.CommitSHA, Ref: run.Ref,
	}
}

func (p *deployHistoryPort) GetRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error) {
	run, found, err := p.bridge.GetRun(ctx, tenantID, runID)
	return toRunRef(run), found, instrument.FromExternal(err)
}

func (p *deployHistoryPort) PreviousGoodRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error) {
	run, found, err := p.bridge.PreviousGoodRun(ctx, tenantID, runID)
	return toRunRef(run), found, instrument.FromExternal(err)
}

func boundsFromConfig(cfg *config.AppConfig) contracts.SettingsBounds {
	if cfg == nil {
		return contracts.SettingsBounds{}
	}
	b := cfg.Rollback.SettingsBounds
	return contracts.SettingsBounds{
		ErrDeltaMax: b.ErrDeltaMax, LatRatioMax: b.LatRatioMax, MinSampleMin: b.MinSampleMin,
		SaturationMaxCeiling: b.SaturationMaxCeiling, SoakMin: seconds(b.SoakSecondsMin), SLOTargetMin: b.SLOTargetMin,
		ProbeThresholdMin: b.ProbeThresholdMin, MaxPerWindowCeiling: b.MaxPerWindowCeiling,
		DrainMin: seconds(b.DrainSecondsMin), CorrelationMinFloor: b.CorrelationMinFloor,
	}
}

func applySettingsDeps(deps *service.ServiceDeps, cfg *config.AppConfig) {
	if cfg == nil {
		return
	}
	deps.SettingsBounds = boundsFromConfig(cfg)
	deps.FalsePositiveWindow = seconds(cfg.Rollback.FalsePositiveWindowSecs)
	deps.OutboxMaxAttempts = cfg.Rollback.Outbox.MaxAttempts
}

func outboxLifecycles(svc *service.AutomatedRollbackService, cfg *config.AppConfig, pool *sql.DB) []kernel.Lifecycle {
	if cfg == nil || cfg.Rollback.Outbox.RelayIntervalSeconds <= 0 || cfg.Rollback.Outbox.BatchSize <= 0 {
		return nil
	}
	ob := cfg.Rollback.Outbox
	relay := lifecycle.NewOutboxRelayLifecycle(svc, seconds(ob.RelayIntervalSeconds), ob.BatchSize)
	relay.SetExclusive(db.NewExclusive(pool, relay.Name()))
	return []kernel.Lifecycle{relay}
}
