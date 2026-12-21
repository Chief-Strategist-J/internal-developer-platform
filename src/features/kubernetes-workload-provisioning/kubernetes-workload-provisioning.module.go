// Package kubernetesworkloadprovisioning: kubernetes-workload-provisioning.module assembles
// the Kubernetes Workload Provisioning feature module (V.3 role 15, X-05).
//
// Blueprint:
//  1. Constructs Postgres store, Kubernetes client, service, handler, and router.
//  2. Consumes cross-feature governance capabilities via index bridge interfaces (X-03, GO-INT-001).
//
// Invariants:
//   - No raw goroutines or timers spawned during BuildModule (G-11).
//   - Never exports internal Service (X-05).
package kubernetesworkloadprovisioning

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	restv1 "internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/api/rest/v1"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/domain/rules"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/ports"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/infrastructure/queries"
	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/service"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ImageSecurityGuard interface {
	CheckImageAdmission(ctx context.Context, tenantID, namespace, repo, digest string) (bool, string, error)
}

type IdentityGuard interface {
	VerifyWorkloadIdentity(ctx context.Context, tenantID, appName, envUID string) (bool, string, error)
}

type ModuleDeps struct {
	DB                    *sql.DB
	Config                *config.AppConfig
	ResilienceCfg         resilience.ResilienceConfig
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
	AsyncDriftPort        AsyncDriftBridge
	RegimeGuard           RegimeGuardBridge
	PolicyGuard           PolicyExceptionBridge
	ImageSecGuard         ImageSecurityGuard
	IdentityGuard         IdentityGuard
	ClusterCatalog        ClusterCatalogBridge
	DockerSecrets         DockerSecretsBridge
	DockerVolumeApproval  DockerVolumeApprovalBridge
	Broker                *messaging.Publisher
}

type asyncDriftPortAdapter struct {
	bridge AsyncDriftBridge
}

func (a *asyncDriftPortAdapter) EvaluateAsyncJobDrift(ctx context.Context, req ports.AsyncJobDriftRequest) (ports.AsyncJobDriftResult, error) {
	res, err := a.bridge.EvaluateAsyncJobDrift(ctx, AsyncJobDriftRequest{
		SubjectID:    req.SubjectID,
		JTI:          req.JTI,
		QueueLatency: req.QueueLatency,
	})
	return ports.AsyncJobDriftResult{
		Revoked:   res.Revoked,
		Reason:    res.Reason,
		Granted:   res.Granted,
		Directive: res.Directive,
	}, err
}

type regimeGuardPortAdapter struct {
	bridge RegimeGuardBridge
}

func (a *regimeGuardPortAdapter) EvaluateWorkloadRegime(ctx context.Context, req ports.RegimeEvaluationRequest) (ports.RegimeEvaluationResult, error) {
	res, err := a.bridge.EvaluateWorkloadRegime(ctx, RegimeEvaluationRequest{
		TenantID:            req.TenantID,
		Namespace:           req.Namespace,
		AuditRetentionDays:  req.AuditRetentionDays,
		HasEncryptedSecrets: req.HasEncryptedSecrets,
		KMSKeyURI:           req.KMSKeyURI,
	})
	mapped := make([]ports.RegimeViolation, 0, len(res.Violations))
	for _, v := range res.Violations {
		mapped = append(mapped, ports.RegimeViolation{
			Rule:    v.Rule,
			Message: v.Message,
		})
	}
	return ports.RegimeEvaluationResult{
		Allowed:    res.Allowed,
		Violations: mapped,
	}, err
}

type policyGuardPortAdapter struct {
	bridge PolicyExceptionBridge
}

func (a *policyGuardPortAdapter) GetActiveExceptionForWorkload(ctx context.Context, tenantID string, namespace string, workloadName string) (*ports.ActivePolicyException, error) {
	exc, err := a.bridge.GetActiveExceptionForWorkload(ctx, tenantID, namespace, workloadName)
	if err != nil || exc == nil {
		return nil, err
	}
	return &ports.ActivePolicyException{
		PublicID:   exc.PublicID,
		ApproverID: exc.ApproverID,
	}, nil
}

type WorkloadModule struct {
	svc        *service.WorkloadProvisioningService
	handler    *restv1.KubernetesWorkloadHandler
	router     *restv1.KubernetesWorkloadRouter
	cluster    *restv1.ClusterInfoRouter
	docker     *restv1.DockerRouter
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *WorkloadModule {
	store := adapters.NewPostgresWorkloadRepositoryAdapter(deps.DB)
	k8sClient := wireK8sClientAdapter(deps)
	svc := service.NewWorkloadProvisioningService(store, k8sClient).WithClock(time.Now)
	wireServiceGuards(svc, deps)
	handler := restv1.NewKubernetesWorkloadHandler(svc)
	router := restv1.NewKubernetesWorkloadRouterWithIdempotency(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &WorkloadModule{svc: svc, handler: handler, router: router, cluster: buildClusterInfoRouter(deps), docker: buildDockerRouter(deps), lifecycles: clusterRelayLifecycles(deps)}
}

func wireK8sClientAdapter(deps ModuleDeps) ports.K8sClientPort {
	if realK8s, err := kubernetes.NewKubernetesClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, deps.Config.Kubernetes.Endpoint, deps.ResilienceCfg); err == nil && realK8s != nil {
		return adapters.NewLiveKubernetesClientAdapter(realK8s)
	}
	return adapters.NewUnavailableK8sClientAdapter()
}

func wireServiceGuards(svc *service.WorkloadProvisioningService, deps ModuleDeps) {
	if deps.AsyncDriftPort != nil {
		svc.WithAsyncDriftPort(&asyncDriftPortAdapter{bridge: deps.AsyncDriftPort})
	}
	if deps.RegimeGuard != nil {
		svc.WithRegimeGuard(&regimeGuardPortAdapter{bridge: deps.RegimeGuard})
	}
	if deps.PolicyGuard != nil {
		svc.WithPolicyGuard(&policyGuardPortAdapter{bridge: deps.PolicyGuard})
	}
	if deps.ImageSecGuard != nil {
		svc.WithImageSecurityGuard(deps.ImageSecGuard)
	}
	if deps.IdentityGuard != nil {
		svc.WithIdentityGuard(deps.IdentityGuard)
	}
}

func (m *WorkloadModule) Name() string                         { return "kubernetes-workload-provisioning" }
func (m *WorkloadModule) Routes() []kernel.Route               { return nil }
func (m *WorkloadModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *WorkloadModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *WorkloadModule) Provides() []string                   { return nil }

func (m *WorkloadModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
	if m.cluster != nil {
		m.cluster.RegisterRoutes(mux)
	}
	if m.docker != nil {
		m.docker.RegisterRoutes(mux)
	}
}

func (m *WorkloadModule) BridgeProvider() WorkloadBridgeProvider {
	return &workloadBridgeProvider{svc: m.svc}
}

type workloadBridgeProvider struct {
	svc *service.WorkloadProvisioningService
}

func (p *workloadBridgeProvider) CountTenantWorkloads(ctx context.Context, tenantID string) (int, error) {
	items, err := p.svc.ListWorkloads(ctx, contracts.FilterCriteria{TenantID: tenantID, Limit: 50})
	return len(items), err
}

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
	svc := service.NewClusterInfoService(adapter, adapter, adapters.NewLogClusterAuditAdapter(), params).WithClock(time.Now)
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
		Enabled: clusterInfoComplete(c), Timeout: time.Duration(c.TimeoutSeconds) * time.Second,
		MaxItems: c.MaxItems, CacheTTL: time.Duration(c.CacheTTLSeconds) * time.Second,
		CacheMaxEntries: c.CacheMaxEntries, EventMessageMaxLen: c.EventMessageMaxLen,
		LabelValueMaxLen: c.LabelValueMaxLen, TenantLabelKey: c.TenantLabelKey,
		LegacyTenantLabel: c.LegacyTenantLabel, DefaultQuotaPreset: c.DefaultQuotaPreset,
		MaxNamespaces: c.MaxNamespaces, ListConcurrency: c.ListConcurrency,
		PartialCacheTTL: time.Duration(c.PartialCacheTTLSec) * time.Second, EventMaxPages: c.EventMaxPages,
		ProtectedNames: c.ProtectedNames, AppNameLabelKey: c.AppNameLabelKey,
		DeployRunAnnotation: c.DeployRunAnnotation, QuotaName: c.QuotaName,
		PVCMaxGi: c.PVCMaxGi, AccessModes: c.AccessModes, ProtectedPrefixes: c.ProtectedPrefixes,
		QuotaPresets: validPresets(c.QuotaPresets),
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
		WithClock(time.Now).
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
		Enabled: dockerConfigComplete(c), EngineAPIVersion: c.EngineAPIVersion,
		RequestTimeout: time.Duration(c.RequestTimeoutSeconds) * time.Second, PullTimeout: time.Duration(c.PullTimeoutSeconds) * time.Second,
		DefaultConnectTime: time.Duration(c.DefaultConnectTimeoutSeconds) * time.Second, MaxConnectTime: time.Duration(c.MaxConnectTimeoutSeconds) * time.Second,
		DefaultStopSeconds: c.DefaultStopTimeoutSeconds, MaxStopSeconds: c.MaxStopTimeoutSeconds,
		MaxItems: c.MaxItems, MaxResponseBytes: c.MaxResponseBytes, DefaultLogTail: c.DefaultLogTail, MaxLogTail: c.MaxLogTail,
		AppIDLabelKey: c.AppIDLabelKey, DeploymentIDLabelKey: c.DeploymentIDLabelKey,
		RequestTimeoutMaxSec: c.RequestTimeoutSecondsMax, PullTimeoutMaxSec: c.PullTimeoutSecondsMax, MaxLogTailCeiling: c.MaxLogTailCeiling,
		AllowedUnixSockets: c.AllowedUnixSockets, AllowedTCPHosts: c.AllowedTCPHosts,
	}
}

func dockerConfigComplete(c config.DockerHostConfig) bool {
	return c.Enabled && c.EngineAPIVersion != "" && c.RequestTimeoutSeconds > 0 && c.PullTimeoutSeconds > 0 &&
		c.DefaultConnectTimeoutSeconds > 0 && c.MaxConnectTimeoutSeconds >= c.DefaultConnectTimeoutSeconds &&
		c.DefaultStopTimeoutSeconds > 0 && c.MaxStopTimeoutSeconds >= c.DefaultStopTimeoutSeconds &&
		c.RequestTimeoutSecondsMax >= c.RequestTimeoutSeconds && c.PullTimeoutSecondsMax >= c.PullTimeoutSeconds && c.MaxLogTailCeiling >= c.MaxLogTail &&
		c.AppIDLabelKey != "" && c.DeploymentIDLabelKey != "" && c.MaxItems > 0 && c.MaxResponseBytes > 0 && c.DefaultLogTail > 0 && c.MaxLogTail >= c.DefaultLogTail
}
