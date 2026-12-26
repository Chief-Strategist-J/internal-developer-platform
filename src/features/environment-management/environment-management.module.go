/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ENVIRONMENT MANAGEMENT MODULE (V.3 role 15, X-05, G-11)

 1. Role:
    - Assembles EnvironmentManagementService and EnvironmentRegistryService with Postgres/memory
    repositories, GCP/ControlPlane HTTP/memory adapters, preview-reaper Lifecycle, and REST router.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11); zero inline comments below this header.
*/
package environmentmanagement

import (
	"context"
	"database/sql"
	"internal-developer-platform/src/infra/db"
	"net/http"
	"strings"
	"time"

	restv1 "internal-developer-platform/src/features/environment-management/internal/api/rest/v1"
	"internal-developer-platform/src/features/environment-management/internal/contracts"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/lifecycle"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/ports"
	"internal-developer-platform/src/features/environment-management/internal/infrastructure/queries"
	"internal-developer-platform/src/features/environment-management/internal/service"
	"internal-developer-platform/src/infra/clients/argocd"
	"internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	DB                     *sql.DB
	Config                 *config.AppConfig
	ResourceManagerBaseURL string
	ServiceUsageBaseURL    string
	CloudBillingBaseURL    string
	GCPBearerToken         string
	HTTPTimeout            time.Duration
	ProjectRepo            ports.ProjectRepositoryPort
	RegistryRepo           ports.EnvironmentRegistryRepositoryPort
	Provisioner            ports.GCPProjectProvisionerPort
	ControlPlane           ports.ControlPlanePort
	BillingBridge          TenantBillingBridge
	AttestationBridge      ArtifactAttestationBridge
	AppEnvSecrets          AppEnvSecretsBridge
	AppLookup              EnvAppLookupBridge
	K8sClient              *kubernetes.KubernetesClient
	ArgoClient             *argocd.ArgoCDClient
	RBACMiddleware         *middleware.RBACMiddleware
	IdempotencyMiddleware  *middleware.IdempotencyMiddleware
	Broker                 *messaging.Publisher
}

type EnvironmentManagementModule struct {
	svc        *service.EnvironmentManagementService
	regSvc     *service.EnvironmentRegistryService
	router     *restv1.EnvironmentManagementRouter
	routes     []kernel.Route
	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *EnvironmentManagementModule {
	mod, err := BuildModuleWithError(deps)
	if err != nil {
		panic(err.Error())
	}
	return mod
}

func BuildModuleWithError(deps ModuleDeps) (*EnvironmentManagementModule, error) {
	if err := validateControlPlaneBootConfig(deps); err != nil {
		return nil, err
	}
	repo, regRepo, err := buildRepositories(deps)
	if err != nil {
		return nil, err
	}
	provisioner := buildProvisioner(deps)
	edgeStore := buildEdgeStore(deps)
	cp := buildControlPlane(deps, edgeStore)
	wireTokenProvider(provisioner, cp)
	settings := buildSettings(deps.Config)
	svc := service.NewEnvironmentManagementServiceWithClock(repo, provisioner, adapters.SystemClock{})
	regSvc := service.NewEnvironmentRegistryServiceWithDeps(regRepo, cp, adapters.SystemClock{}, adapters.UUIDGenerator{}, settings)
	wireRegistryBridges(deps, regSvc)
	configureAppEnvService(deps, regSvc, regRepo)
	regSvc.SetEdgeSettingsStore(edgeStore)
	sink := adapters.OutboxSink{Rows: regRepo}
	if hasAlertDestination(deps) {
		sink.Alerts = cp
	}
	if deps.Broker != nil {
		sink.Broker = deps.Broker
	}
	return assembleEnvironmentModule(deps, svc, regSvc, settings, sink), nil
}

func wireRegistryBridges(deps ModuleDeps, regSvc *service.EnvironmentRegistryService) {
	if deps.BillingBridge != nil {
		regSvc.SetBillingPort(deps.BillingBridge)
	}
	if deps.AttestationBridge != nil {
		regSvc.SetAttestationPort(deps.AttestationBridge)
	}
}

func hasAlertDestination(deps ModuleDeps) bool {
	return deps.ControlPlane != nil || (deps.Config != nil && !hasEmptyString(deps.Config.EnvironmentManagement.CIRunnerBaseURL))
}

func configureAppEnvService(deps ModuleDeps, regSvc *service.EnvironmentRegistryService, regRepo ports.EnvironmentRegistryRepositoryPort) {
	appEnvRepo, _ := regRepo.(ports.AppEnvRepositoryPort)
	var params contracts.AppEnvParams
	if deps.Config != nil {
		em := deps.Config.EnvironmentManagement
		params = contracts.AppEnvParams{
			MaxVariables: em.MaxAppVariables, MaxVariableValueBytes: em.MaxVariableValueBytes,
			ReservedKeyPrefix: em.ReservedVarKeyPrefix, MaxFeatureFlags: em.MaxFeatureFlags,
			MaxRotateKeys: em.MaxRotateKeys, SecretGenMinLen: em.SecretGenerateMinLen,
			SecretGenMaxLen: em.SecretGenerateMaxLen, SecretGenDefLen: em.SecretGenerateDefLen,
			SecretPathPrefix: em.AppSecretPathPrefix, AsyncOpPrefix: em.AsyncOperationPathPrefix,
		}
	}
	regSvc.ConfigureAppEnv(appEnvRepo, deps.AppEnvSecrets, deps.AppLookup, params)
}

func (m *EnvironmentManagementModule) SetEnvAppLookupBridge(b EnvAppLookupBridge) {
	m.regSvc.SetEnvAppLookup(b)
}

func assembleEnvironmentModule(deps ModuleDeps, svc *service.EnvironmentManagementService, regSvc *service.EnvironmentRegistryService, settings contracts.RegistrySettings, sink adapters.OutboxSink) *EnvironmentManagementModule {
	router := restv1.NewEnvironmentManagementRouter(restv1.NewEnvironmentManagementHandler(svc), restv1.NewEnvironmentRegistryHandler(regSvc), deps.RBACMiddleware, deps.IdempotencyMiddleware)
	if deps.Config != nil {
		router.SetRoutePaths(deps.Config.Endpoints.RoutePaths["environment_management"])
	}
	lc := lifecycle.NewPreviewReaperLifecycle(regSvc, time.Duration(settings.ReaperIntervalSeconds)*time.Second)
	lc.SetDriftInterval(time.Duration(settings.DriftIntervalSeconds) * time.Second)
	k8s, argo := resolveInfraClients(deps)
	lc.SetInfraClients(k8s, argo)
	lc.SetExclusive(db.NewExclusive(deps.DB, lc.Name()))
	return &EnvironmentManagementModule{
		svc: svc, regSvc: regSvc, router: router, routes: router.KernelRoutes(), lifecycles: append(relayLifecycles(deps.DB, sink), lc),
	}
}

func buildRepositories(deps ModuleDeps) (ports.ProjectRepositoryPort, ports.EnvironmentRegistryRepositoryPort, error) {
	if deps.DB != nil {
		return adapters.NewPostgresRepositoryAdapter(deps.DB), adapters.NewPostgresRegistryAdapter(deps.DB), nil
	}
	if deps.ProjectRepo != nil && deps.RegistryRepo != nil {
		return deps.ProjectRepo, deps.RegistryRepo, nil
	}
	return nil, nil, sharedErrors.NewInternalError("postgresql DB is required for environment-management: fail-closed")
}

func buildProvisioner(deps ModuleDeps) ports.GCPProjectProvisionerPort {
	if deps.Provisioner != nil {
		return deps.Provisioner
	}
	rm, su, cb, tok, timeout := resolveGCPEndpoints(deps)
	p := adapters.NewGCPHTTPProvisionerAdapter(rm, su, cb, tok, timeout)
	if deps.Config != nil {
		p.SetEndpoints(deps.Config.Endpoints.External["environment_management"])
	}
	return p
}

func wireTokenProvider(p ports.GCPProjectProvisionerPort, cp ports.ControlPlanePort) {
	if concreteP, ok := p.(*adapters.GCPHTTPProvisionerAdapter); ok {
		if concreteCP, ok := cp.(*adapters.ControlPlaneHTTPAdapter); ok {
			concreteP.SetTokenProvider(concreteCP.TokenForSARole)
		}
	}
}

func resolveGCPEndpoints(deps ModuleDeps) (string, string, string, string, time.Duration) {
	rm, su, cb, tok, timeout := deps.ResourceManagerBaseURL, deps.ServiceUsageBaseURL, deps.CloudBillingBaseURL, deps.GCPBearerToken, deps.HTTPTimeout
	if deps.Config != nil {
		em := deps.Config.EnvironmentManagement
		if rm == "" {
			rm = em.ResourceManagerBaseURL
		}
		if su == "" {
			su = em.ServiceUsageBaseURL
		}
		if cb == "" {
			cb = em.CloudBillingBaseURL
		}
		if tok == "" {
			tok = em.BearerToken
		}
		if timeout <= 0 && em.ClientTimeoutSeconds > 0 {
			timeout = time.Duration(em.ClientTimeoutSeconds) * time.Second
		}
	}
	return rm, su, cb, tok, timeout
}

func validateControlPlaneBootConfig(deps ModuleDeps) error {
	if deps.Config == nil || strings.ToLower(strings.TrimSpace(deps.Config.EnvironmentManagement.ControlPlaneFailMode)) != "fail_boot" {
		return nil
	}
	em := deps.Config.EnvironmentManagement
	if deps.Provisioner == nil && hasEmptyString(em.ResourceManagerBaseURL, em.ServiceUsageBaseURL, em.CloudBillingBaseURL) {
		return sharedErrors.NewInternalError("fail_boot: environment-management GCP provisioner base URLs are required")
	}
	if deps.ControlPlane == nil {
		if hasEmptyString(em.OrgPolicyBaseURL, em.AccessContextBaseURL, em.IAMDenyBaseURL, em.ComputeBaseURL, em.LoggingBaseURL, em.AssetInventoryBaseURL, em.IAMBaseURL) {
			return sharedErrors.NewInternalError("fail_boot: environment-management GCP posture/audit URLs are required")
		}
		if err := validateGitAndCIBootConfig(em); err != nil {
			return err
		}
	}
	return nil
}

func validateGitAndCIBootConfig(em config.EnvironmentManagementConfig) error {
	if hasEmptyString(em.GitHostBaseURL, em.CIRunnerBaseURL, em.CloudBuildProjectID) {
		return sharedErrors.NewInternalError("fail_boot: environment-management Git/CloudBuild URLs and project are required")
	}
	if strings.EqualFold(strings.TrimSpace(em.GitProvider), "gitlab") {
		if strings.TrimSpace(em.GitLabProjectID) == "" {
			return sharedErrors.NewInternalError("fail_boot: gitlab_project_id is required when git_provider=gitlab")
		}
		return nil
	}
	if hasEmptyString(em.GitHubOwner, em.GitHubRepo) {
		return sharedErrors.NewInternalError("fail_boot: github_owner and github_repo are required when git_provider=github")
	}
	return nil
}

func hasEmptyString(vals ...string) bool {
	for _, v := range vals {
		if strings.TrimSpace(v) == "" {
			return true
		}
	}
	return false
}

func buildEdgeStore(deps ModuleDeps) ports.EdgeSettingsStore {
	if deps.DB == nil {
		return nil
	}
	return adapters.NewPostgresEdgeSettingsStore(deps.DB)
}

func buildControlPlane(deps ModuleDeps, edge ports.EdgeSettingsStore) ports.ControlPlanePort {
	if deps.ControlPlane != nil {
		return deps.ControlPlane
	}
	var cfg adapters.ControlPlaneHTTPConfig
	if deps.Config != nil {
		cfg = mapControlPlaneConfig(deps.Config)
	}
	cfg.K8sClient, cfg.ArgoClient = resolveInfraClients(deps)
	if edge != nil {
		cfg.EdgeSettings = edge.LoadEdgeSettings
	}
	return adapters.NewControlPlaneHTTPAdapter(cfg)
}

func resolveInfraClients(deps ModuleDeps) (*kubernetes.KubernetesClient, *argocd.ArgoCDClient) {
	k8s := deps.K8sClient
	if k8s == nil && deps.Config != nil && (deps.Config.Kubernetes.KubeconfigPath != "" || deps.Config.Kubernetes.Endpoint != "") {
		if realK8s, err := kubernetes.NewKubernetesClientFromConfig(deps.Config.Kubernetes.KubeconfigPath, deps.Config.Kubernetes.Endpoint, resilience.DefaultResilienceConfig()); err == nil {
			k8s = realK8s
		} else {
			instrument.Log(context.Background(), observability.LogLevelWarn, "environment-management kubernetes client unavailable", observability.String("error", err.Error()))
		}
	}
	argo := deps.ArgoClient
	if argo == nil && deps.Config != nil && deps.Config.ArgoCD.Endpoint != "" {
		argo = argocd.NewArgoCDClient(argocd.ArgoCDClientConfig{
			BaseURL: deps.Config.ArgoCD.Endpoint, AuthToken: deps.Config.ArgoCD.Token,
		}, resilience.DefaultResilienceConfig())
	}
	return k8s, argo
}

func mapControlPlaneConfig(cfg *config.AppConfig) adapters.ControlPlaneHTTPConfig {
	em := cfg.EnvironmentManagement
	return adapters.ControlPlaneHTTPConfig{
		STSBaseURL: em.STSBaseURL, IAMCredentialsURL: em.IAMCredentialsBaseURL, MetadataServerBaseURL: em.MetadataServerBaseURL,
		OrgPolicyBaseURL: em.OrgPolicyBaseURL, AccessContextBaseURL: em.AccessContextBaseURL, GCSBaseURL: em.GCSBaseURL,
		ResourceManagerBaseURL: em.ResourceManagerBaseURL, CloudBillingBaseURL: em.CloudBillingBaseURL, KMSBaseURL: em.KMSBaseURL,
		PAMBaseURL: em.PAMBaseURL, AssetInventoryBaseURL: em.AssetInventoryBaseURL, GKEBaseURL: em.GKEBaseURL,
		IAMDenyBaseURL: em.IAMDenyBaseURL, ComputeBaseURL: em.ComputeBaseURL, CloudDNSBaseURL: em.CloudDNSBaseURL,
		LoggingBaseURL: em.LoggingBaseURL, IAMBaseURL: em.IAMBaseURL, IAPBaseURL: em.IAPBaseURL,
		GitHostBaseURL: em.GitHostBaseURL, CIRunnerBaseURL: em.CIRunnerBaseURL, GitProvider: em.GitProvider,
		GitHubOwner: em.GitHubOwner, GitHubRepo: em.GitHubRepo, GitHubBaseBranch: em.GitHubBaseBranch,
		GitHubAppID: em.GitHubAppID, GitHubAppInstallationID: em.GitHubAppInstallationID,
		GitHubAppPrivateKeyPEM: em.GitHubAppPrivateKeyPEM, GitLabProjectID: em.GitLabProjectID, CloudBuildProjectID: em.CloudBuildProjectID,
		WIFAudience: em.WIFAudience, RuntimeOIDCToken: em.RuntimeOIDCToken, GitHostToken: em.GitHostToken,
		TFStateBucket: em.TFStateBucket, TFStateKMSKey: em.TFStateKMSKey, CloudDNSZone: em.CloudDNSZone,
		CloudDNSProjectID: em.CloudDNSProjectID, IAPBackendService: em.IAPBackendService, ServiceAccounts: em.ServiceAccounts,
		BootstrapProfiles: mapBootstrapProfiles(em.BootstrapProfiles), FailMode: em.ControlPlaneFailMode, BearerToken: em.BearerToken,
		TokenLifetimeSeconds: int64(em.TokenLifetimeSeconds), Endpoints: cfg.Endpoints.External["environment_management"],
		Timeout: time.Duration(em.ClientTimeoutSeconds) * time.Second,
	}
}

func mapBootstrapProfiles(in map[string][]config.BootstrapSAProfile) map[string][]contracts.BootstrapSAProfile {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]contracts.BootstrapSAProfile, len(in))
	for topo, profiles := range in {
		mapped := make([]contracts.BootstrapSAProfile, 0, len(profiles))
		for _, p := range profiles {
			mapped = append(mapped, contracts.BootstrapSAProfile{
				AccountID: p.AccountID, DisplayName: p.DisplayName, Roles: p.Roles, RoleKeys: p.RoleKeys,
			})
		}
		out[topo] = mapped
	}
	return out
}

func buildSettings(cfg *config.AppConfig) contracts.RegistrySettings {
	s := contracts.DefaultRegistrySettings()
	if cfg == nil {
		return s
	}
	em := cfg.EnvironmentManagement
	overrideInt64(&s.JITMaxSeconds, em.JITMaxSeconds)
	overrideInt64(&s.PromoSoakSeconds, em.PromoSoakSeconds)
	overrideInt64(&s.ReaperIntervalSeconds, em.ReaperIntervalSeconds)
	s.DriftIntervalSeconds = int64(em.DriftIntervalSeconds)
	overrideInt64(&s.FlowWarnSeconds, em.FlowWarnSeconds)
	overrideInt64(&s.PerimeterSoakSeconds, em.PerimeterSoakSeconds)
	overrideInt64(&s.EmergencyReviewSeconds, em.EmergencyReviewSeconds)
	s.TFStateBucket, s.TFStateKMSKey = em.TFStateBucket, em.TFStateKMSKey
	s.IAPBackendService, s.CloudDNSZone, s.CloudDNSProjectID = em.IAPBackendService, em.CloudDNSZone, em.CloudDNSProjectID
	if em.TenantDefaultQuota > 0 {
		s.TenantDefaultQuota = em.TenantDefaultQuota
	}
	return s
}

func overrideInt64(dst *int64, val int) {
	if val > 0 {
		*dst = int64(val)
	}
}

func (m *EnvironmentManagementModule) Name() string                         { return "environment-management" }
func (m *EnvironmentManagementModule) Routes() []kernel.Route               { return m.routes }
func (m *EnvironmentManagementModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *EnvironmentManagementModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *EnvironmentManagementModule) Provides() []string                   { return nil }

func (m *EnvironmentManagementModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *EnvironmentManagementModule) BridgeProvider() EnvironmentBridgeProvider {
	return &environmentBridgeProvider{svc: m.svc}
}

type environmentBridgeProvider struct {
	svc *service.EnvironmentManagementService
}

func (p *environmentBridgeProvider) CountTenantProjects(ctx context.Context, tenantID string) (int, error) {
	projects, err := p.svc.ListProjects(ctx, tenantID)
	return len(projects), err
}

func relayLifecycles(pool *sql.DB, sink adapters.OutboxSink) []kernel.Lifecycle {
	if pool == nil || (sink.Broker == nil && sink.Alerts == nil) {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, sink, messaging.Outbox{
		Source: "environment-management", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}
