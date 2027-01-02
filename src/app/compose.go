/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COMPOSITION ROOT PLATFORM SERVICES (L-02, L-03, H-74, H-77)

 1. Role:
    - Single composition root constructing all 19 feature modules in dependency order,
    wiring capability bindings and X-03 bridges, binding orchestration step/process
    contracts to WorkerManager, and managing orchestration worker lifecycles.
 2. Invariants:
    - Zero goroutine spawns or time.NewTicker calls in BuildPlatformServices (G-11).
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
*/
package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	infradb "internal-developer-platform/src/infra/db"
	"internal-developer-platform/src/shared/constants"
	authz "internal-developer-platform/src/shared/kernel/capabilities/authz"

	k8s "k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/app/bridges"
	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	autoscaling "internal-developer-platform/src/features/autoscaling"
	centralizedobservability "internal-developer-platform/src/features/centralized-observability"
	costallocation "internal-developer-platform/src/features/cost-allocation"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	disasterrecovery "internal-developer-platform/src/features/disaster-recovery"
	environmentmanagement "internal-developer-platform/src/features/environment-management"
	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	healthchecks "internal-developer-platform/src/features/health-checks"
	identityintegration "internal-developer-platform/src/features/identity-integration"
	imagesecurity "internal-developer-platform/src/features/image-security"
	incidentmanagement "internal-developer-platform/src/features/incident-management"
	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	"internal-developer-platform/src/features/mesh"
	platformaudittrail "internal-developer-platform/src/features/platform-audit-trail"
	platformregime "internal-developer-platform/src/features/platform-regime"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	"internal-developer-platform/src/features/routing"
	secretsmanagement "internal-developer-platform/src/features/secrets-management"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	serverdeployment "internal-developer-platform/src/features/server-deployment"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	servicetemplates "internal-developer-platform/src/features/service-templates"
	slomanagement "internal-developer-platform/src/features/slo-management"
	sourcecontrolintegration "internal-developer-platform/src/features/source-control-integration"
	"internal-developer-platform/src/infra/clients/kms"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	infraorch "internal-developer-platform/src/infra/orchestration"
	"internal-developer-platform/src/shared/kernel"
	"internal-developer-platform/src/shared/types"
)

type PlatformServices struct {
	OperationStatus            http.HandlerFunc
	Registry                   *Registry
	Bindings                   CapabilityBindings
	RetentionLifecycle         kernel.Lifecycle
	WorkerManager              *infraorch.WorkerManager
	RBACModule                 *rbac.RBACModule
	GitOpsModule               *gitopsreconciliation.GitOpsModule
	WorkloadModule             *kubernetesworkloadprovisioning.WorkloadModule
	AuditTrailModule           *platformaudittrail.PlatformAuditTrailModule
	SecretsModule              *secretsmanagement.SecretsManagementModule
	IncidentModule             *incidentmanagement.IncidentManagementModule
	ObservabilityModule        *centralizedobservability.CentralizedObservabilityModule
	RegimeModule               *platformregime.PlatformRegimeModule
	PolicyModule               *policyascode.PolicyAsCodeModule
	CatalogModule              *servicecatalog.ServiceCatalogModule
	HealthModule               *healthchecks.HealthChecksModule
	DRModule                   *disasterrecovery.DisasterRecoveryModule
	ImageSecModule             *imagesecurity.ImageSecurityModule
	IdentityModule             *identityintegration.IdentityModule
	SelfServiceModule          *selfserviceprovisioning.SelfServiceProvisioningModule
	AutoscalingModule          *autoscaling.AutoscalingModule
	AutomatedRollbackModule    *automatedrollback.AutomatedRollbackModule
	InfrastructureAsCodeModule *infrastructureascode.InfrastructureAsCodeModule
	CostAllocationModule       *costallocation.CostAllocationModule
	DeploymentStrategiesModule *deploymentstrategies.DeploymentStrategiesModule
	EnvironmentMgmtModule      *environmentmanagement.EnvironmentManagementModule
	SLOManagementModule        *slomanagement.SLOManagementModule
	OrchestratorModule         *deploymentorchestrator.DeploymentOrchestratorModule
	SourceControlModule        *sourcecontrolintegration.SourceControlModule
	TemplatesModule            *servicetemplates.ServiceTemplatesModule
	MeshModule                 *mesh.MeshModule
	RoutingModule              *routing.RoutingModule
	ServerDeploymentModule     *serverdeployment.ServerDeploymentModule
}

type sharedMiddleware struct {
	authorizer authz.Authorizer
	resCfg     resilience.ResilienceConfig
	rbacMW     *middleware.RBACMiddleware
	idempMW    *middleware.IdempotencyMiddleware
	broker     *messaging.Publisher
}

func newSharedMiddleware(c config.MessagingConfig, mw sharedMiddleware) (sharedMiddleware, error) {
	broker, err := connectBroker(c)
	mw.broker = broker
	return mw, err
}

func BuildPlatformServices(db *sql.DB, cfg *config.AppConfig) (*PlatformServices, error) {
	if db == nil {
		return nil, fmt.Errorf("database connection is required for production persistence")
	}
	resilience.SetGlobalKillSwitches(cfg.FeatureFlags.DisabledIntegrationsMap())
	idempMW := middleware.NewIdempotencyMiddlewareWithStores(db, cfg.API)
	rbacMod := rbac.BuildModule(rbac.ModuleDeps{DB: db, Config: cfg, IdempotencyMiddleware: idempMW})
	bindings := CapabilityBindings{Authorizer: rbacMod.Authorizer()}
	rbacMW := middleware.NewRBACMiddleware(bindings.Authorizer).WithServerPolicy(cfg)
	mw, err := newSharedMiddleware(cfg.Messaging, sharedMiddleware{resCfg: resilience.DefaultResilienceConfig(), rbacMW: rbacMW, idempMW: idempMW, authorizer: bindings.Authorizer})
	if err != nil {
		return nil, err
	}
	out := &PlatformServices{Bindings: bindings, RBACModule: rbacMod}
	out.OperationStatus = rbacMW.RequirePermission(authz.ResourceInfrastructure, authz.ActionRead, middleware.OperationStatus(infradb.NewPostgresIdempotencyStore(db)))
	if err := buildSecurityModules(db, cfg, mw, out); err != nil {
		return nil, err
	}
	buildCoreDomainModules(db, cfg, mw, out)
	buildDeliveryModules(db, cfg, mw, out)
	if err := buildPlatformAddonModules(db, cfg, mw, out); err != nil {
		return nil, err
	}
	buildOrchestratorModule(db, cfg, mw, out)
	out.InfrastructureAsCodeModule = infrastructureascode.BuildModule(infrastructureascode.ModuleDeps{
		DB: db, SCMTargets: iacSCMTargets(cfg, out), Config: cfg, ResilienceCfg: mw.resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
		ConnectorSecrets: bridges.NewIaCSecretsBridge(out.SecretsModule.Secrets(), time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds))*time.Second),
	})
	if err := buildNetworkModules(db, cfg, mw, out); err != nil {
		return nil, err
	}
	out.ServerDeploymentModule = buildServerDeploymentModule(db, cfg, mw, out)
	wirePostBuildBridges(cfg, out)
	finalizeRegistry(db, out)
	return out, nil
}

func finalizeRegistry(db *sql.DB, out *PlatformServices) {
	out.Registry = buildModuleRegistry(out)
	out.RetentionLifecycle = NewRetentionLifecycle(db, defaultRetentionInterval)
	out.WorkerManager = extractWorkerManager(out.OrchestratorModule)
	out.Registry.BindOrchestration(out.WorkerManager)
}

func buildPlatformAddonModules(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	if err := buildSLOManagementModule(db, cfg, mw, out); err != nil {
		return err
	}
	return buildSourceControlModule(db, cfg, mw, out)
}

func secretsConfig(c config.SecretsManagementConfig, shutdownDeadlineSeconds int) secretsmanagement.Config {
	var hosts []string
	for _, h := range strings.Split(c.AllowedDatabaseHosts, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return secretsmanagement.Config{
		MaxSecretBytes: c.MaxSecretBytes, MaxPathLength: c.MaxPathLength, MaxListLimit: c.MaxListLimit,
		RelayIntervalSeconds: c.RelayIntervalSeconds, RelayBatchSize: c.RelayBatchSize, OutboxRetentionDays: c.OutboxRetentionDays,
		DefaultLeaseTTLSeconds: c.DefaultLeaseTTLSeconds, MaxLeaseTTLSeconds: c.MaxLeaseTTLSeconds, MinLeaseTTLSeconds: c.MinLeaseTTLSeconds,
		IssueTimeoutSeconds: c.IssueTimeoutSeconds, RetrievalTTLSeconds: c.RetrievalTTLSeconds, UpstreamTimeoutSeconds: c.UpstreamTimeoutSeconds,
		SweepIntervalSeconds: c.SweepIntervalSeconds, SweepBatchSize: c.SweepBatchSize,
		MaxRevokeAttempts: c.MaxRevokeAttempts, RevokeBackoffSeconds: c.RevokeBackoffSeconds, MaxRevokeBackoffSeconds: c.MaxRevokeBackoffSeconds,
		MaxGrantRoles: c.MaxGrantRoles, AllowedDatabaseHosts: hosts,
		RevokeAmplificationCap: c.RevokeAmplificationCap, RevokeJitterPercent: c.RevokeJitterPercent,
		ShutdownDeadlineSeconds: shutdownDeadlineSeconds,
	}
}

func isLocalKubeFallbackAllowed(environment string) bool {
	e := strings.ToLower(strings.TrimSpace(environment))
	return e == "" || e == "dev" || e == "development" || e == "local"
}

func detectUserKubeconfig() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	candidate := filepath.Join(home, ".kube", "config")
	if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
		return candidate
	}
	return ""
}

func resolveLocalKubeClientset(cfg *config.AppConfig, resCfg resilience.ResilienceConfig) k8s.Interface {
	if cfg == nil {
		return nil
	}
	client, err := k8sclient.NewKubernetesClientFromConfig(cfg.Kubernetes.KubeconfigPath, cfg.Kubernetes.Endpoint, resCfg)
	if (err != nil || client == nil) && cfg.Kubernetes.KubeconfigPath == "" && isLocalKubeFallbackAllowed(cfg.Environment) {
		if kubePath := detectUserKubeconfig(); kubePath != "" {
			client, err = k8sclient.NewKubernetesClientFromConfig(kubePath, "", resCfg)
		}
	}
	if err != nil || client == nil {
		return nil
	}
	return client.Clientset()
}

func resolveKMSClient(cfg *config.AppConfig, kubeCS k8s.Interface) kms.KMSClientPort {
	if kubeCS == nil {
		return nil
	}
	return kms.NewK8sKMSClient(kubeCS, cfg.Build.IsolatedNamespace)
}

func buildSecurityModules(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	out.AuditTrailModule = platformaudittrail.BuildModule(platformaudittrail.ModuleDeps{IdempotencyMiddleware: mw.idempMW, DB: db, Config: cfg.PlatformAuditTrail, RBACMiddleware: mw.rbacMW, Events: auditEvents(mw.broker, cfg.Messaging)})
	kubeCS := resolveLocalKubeClientset(cfg, mw.resCfg)
	var err error
	out.SecretsModule, err = secretsmanagement.BuildModule(secretsmanagement.ModuleDeps{
		DB: db, KMS: resolveKMSClient(cfg, kubeCS), Publisher: secretsEvents(mw.broker), RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		Config: secretsConfig(cfg.SecretsManagement, cfg.Server.ShutdownDeadlineSeconds),
	})
	if err != nil {
		return err
	}
	out.IncidentModule, err = incidentmanagement.BuildModule(incidentmanagement.ModuleDeps{
		DB: db, Broker: mw.broker, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		Config: incidentmanagement.Config{
			WebhookTokens: cfg.IncidentManagement.WebhookTokens, PagerTargets: cfg.IncidentManagement.PagerTargets,
			ShutdownDeadline: time.Duration(cfg.Server.ShutdownDeadlineSeconds) * time.Second,
		},
	})
	if err != nil {
		return err
	}
	return buildObservabilityModule(db, cfg, mw, out)
}

func buildCoreDomainModules(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) {
	hop := time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second
	regimeBaseline := platformregime.DefaultBaselinePolicyConfig()
	out.RegimeModule = platformregime.BuildModule(platformregime.ModuleDeps{DB: db, Baseline: &regimeBaseline, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW})
	out.PolicyModule = policyascode.BuildModule(policyascode.ModuleDeps{DB: db, Broker: mw.broker, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW})
	out.ImageSecModule = imagesecurity.BuildModule(imagesecurity.ModuleDeps{
		DB: db, Broker: mw.broker, Config: cfg, RegistrySecrets: bridges.NewImageSecuritySecretsBridge(out.SecretsModule.Secrets(), hop),
		RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
	})
	out.IdentityModule = identityintegration.BuildModule(identityintegration.ModuleDeps{Secrets: bridges.NewIdentitySecretsBridge(out.SecretsModule.Secrets(), hop),
		DB: db, Config: cfg, DirectoryBaseURL: cfg.Identity.DirectoryBaseURL, WIFBaseURL: cfg.Identity.WIFBaseURL,
		GitHostBaseURL: cfg.Identity.GitHostBaseURL, BearerToken: cfg.Identity.ClientBearerToken,
		DownstreamRevoker: bridges.NewIdentityRBACRevocationBridge(out.RBACModule.RevocationProvider()),
		SessionTokens:     out.RBACModule.SessionTokenProvider(),
		Broker:            mw.broker, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
	})
	out.CatalogModule = servicecatalog.BuildModule(servicecatalog.ModuleDeps{
		DB: db, Broker: mw.broker, Config: cfg, SecretRefVerifier: bridges.NewServiceCatalogSecretVerifierBridge(out.SecretsModule.Secrets(), hop),
		RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
	})
	out.TemplatesModule = buildServiceTemplatesModule(db, cfg, mw, bridges.NewServiceTemplatesAuditBridge(out.AuditTrailModule, hop))
	out.HealthModule = healthchecks.BuildModule(db, cfg.Redis.Address, time.Duration(cfg.Redis.TimeoutSeconds)*time.Second)
	out.DRModule = disasterrecovery.BuildModule(disasterrecovery.ModuleDeps{DB: db, Config: cfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW})
}

func buildServiceTemplatesModule(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, audit servicetemplates.PolicyAuditor) *servicetemplates.ServiceTemplatesModule {
	c := cfg.ServiceTemplates
	timeout := time.Duration(c.RequestTimeoutSeconds) * time.Second
	mod, err := servicetemplates.BuildModule(servicetemplates.ModuleDeps{
		DB: db, Broker: mw.broker, ResilienceCfg: mw.resCfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		SCMConfig: servicetemplates.SCMConfig{
			BaseURL: c.SCMURL, BearerToken: c.SCMToken, BotAuthor: c.SCMBotAuthor, BotEmail: c.SCMBotEmail,
			SigningSecret: []byte(c.SCMSigningSecret), RequestTimeout: timeout, AllowedHosts: c.AllowedHosts,
		},
		CIConfig:          servicetemplates.CIConfig{BaseURL: c.CIURL, BearerToken: c.CIToken, RequestTimeout: timeout, AllowedHosts: c.AllowedHosts},
		WorkloadAPIConfig: servicetemplates.WorkloadAPIConfig{BaseURL: c.WorkloadAPIURL, BearerToken: c.WorkloadAPIToken, RequestTimeout: timeout, AllowedHosts: c.AllowedHosts},
		MaxPageLimit:      c.MaxPageLimit,
		Audit:             audit,
	})
	if err != nil {
		panic(fmt.Sprintf("service-templates wiring: %v", err))
	}
	return mod
}

func buildDeliveryModules(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) {
	out.GitOpsModule = gitopsreconciliation.BuildModule(gitopsreconciliation.ModuleDeps{
		DB: db, Config: cfg, ResilienceCfg: mw.resCfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		TaskLeasePort:  bridges.NewGitopsRBACBridge(out.RBACModule.BridgeProvider()),
		Publisher:      gitopsEvents(mw.broker),
		WebhookSecrets: bridges.NewGitOpsSecretsBridge(out.SecretsModule.Secrets(), time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds))*time.Second),
		WebhookAudit:   bridges.NewGitOpsAuditBridge(out.AuditTrailModule, time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds))*time.Second),
	})
	out.WorkloadModule = kubernetesworkloadprovisioning.BuildModule(kubernetesworkloadprovisioning.ModuleDeps{
		DB: db, Config: cfg, ResilienceCfg: mw.resCfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		AsyncDriftPort: bridges.NewWorkloadRBACBridge(out.RBACModule.BridgeProvider()), RegimeGuard: bridges.NewWorkloadRegimeBridge(out.RegimeModule.BridgeProvider()),
		PolicyGuard: bridges.NewWorkloadPolicyBridge(out.PolicyModule.BridgeProvider()), ImageSecGuard: bridges.NewWorkloadImageSecurityBridge(out.ImageSecModule.BridgeProvider()),
		IdentityGuard:  bridges.NewWorkloadIdentityBridge(out.IdentityModule.BridgeProvider()),
		ClusterCatalog: bridges.NewWorkloadClusterCatalogBridge(clusterCatalogProvider(out)),
		DockerSecrets:  bridges.NewWorkloadDockerSecretsBridge(out.SecretsModule.Secrets(), time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds))*time.Second),
		Broker:         mw.broker,
	})
	out.SelfServiceModule = selfserviceprovisioning.BuildModule(selfserviceprovisioning.ModuleDeps{
		DB: db, Config: cfg, K8sClient: resolveLocalKubeClientset(cfg, mw.resCfg), RedisAddr: cfg.Redis.Address, ResilienceCfg: mw.resCfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		GCPAllowedAPIBaseURLs: cfg.GCP.AllowedAPIBaseURLs,
		GCPCredentials:        bridges.NewSelfServiceSecretsBridge(out.SecretsModule.Secrets(), time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds))*time.Second),
		Broker:                mw.broker,
		CloudSessions:         bridges.NewSelfServiceCloudSessionBridge(func() *infrastructureascode.InfrastructureAsCodeModule { return out.InfrastructureAsCodeModule }),
	})
	out.AutoscalingModule = autoscaling.BuildModule(autoscaling.ModuleDeps{RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW})
	out.DeploymentStrategiesModule = deploymentstrategies.BuildModule(deploymentstrategies.ModuleDeps{
		DB: db, Config: cfg, ResilienceCfg: mw.resCfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		DRGuard:    bridges.NewDeploymentDRBridge(out.DRModule.BridgeProvider()),
		DeployRuns: bridges.NewStrategiesDeployRunBridge(deployRunProvider(out)),
	})
	buildRollbackCostAndEnvModules(db, cfg, mw, out)
}

func buildRollbackCostAndEnvModules(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) {
	out.AutomatedRollbackModule = automatedrollback.BuildModule(automatedrollback.ModuleDeps{
		DB: db, Config: cfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		Publisher:     rollbackEvents(mw.broker),
		DeployHistory: bridges.NewRollbackDeployHistoryBridge(deployRunProvider(out)),
	})
	out.CostAllocationModule = costallocation.BuildModule(costallocation.ModuleDeps{
		DB: db, Broker: mw.broker, Config: cfg, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW, CatalogBridge: bridges.NewCostCatalogBridge(out.CatalogModule.BridgeProvider()),
		OperatorTenantID: cfg.CostAllocation.OperatorTenantID,
	})
	hop := time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second
	out.EnvironmentMgmtModule = environmentmanagement.BuildModule(environmentmanagement.ModuleDeps{
		DB: db, Config: cfg, BillingBridge: bridges.NewEnvCostBridge(out.CostAllocationModule.BridgeProvider()),
		AttestationBridge: bridges.NewEnvImageSecurityBridge(out.ImageSecModule.BridgeProvider()),
		AppEnvSecrets:     bridges.NewEnvAppSecretsBridge(out.SecretsModule.Secrets(), hop),
		RBACMiddleware:    mw.rbacMW, IdempotencyMiddleware: mw.idempMW, Broker: mw.broker,
	})
}

func buildOrchestratorModule(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) {
	hop := time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second
	eco := &bridges.OrchestratorEcosystemBridge{
		Regime: out.RegimeModule.BridgeProvider(), DR: out.DRModule.BridgeProvider(), Health: out.HealthModule.BridgeProvider(),
		Catalog: out.CatalogModule.BridgeProvider(), Environment: out.EnvironmentMgmtModule.BridgeProvider(),
		Provisioning: out.SelfServiceModule.BridgeProvider(), Workload: out.WorkloadModule.BridgeProvider(),
		GitOps: out.GitOpsModule.BridgeProvider(), Strategies: out.DeploymentStrategiesModule.BridgeProvider(),
		Autoscaling: out.AutoscalingModule.BridgeProvider(), Cost: out.CostAllocationModule.BridgeProvider(),
		Rollback: out.AutomatedRollbackModule.BridgeProvider(), SLO: out.SLOManagementModule.BridgeProvider(),
	}
	imageSec := bridges.NewOrchestratorImageSecurityBridge(out.ImageSecModule.BridgeProvider())
	out.OrchestratorModule = deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{Members: bridges.NewOrchestratorMemberDirectory(out.IdentityModule),
		Broker: mw.broker,
		DB:     db, Config: cfg, ResilienceCfg: mw.resCfg, AllowImageTags: strings.TrimSpace(cfg.Environment) != "" && isLocalKubeFallbackAllowed(cfg.Environment),
		SecurityGate: imageSec, ImageGate: bridges.NewOrchestratorImageGate(imageSec),
		PolicyGate:   bridges.NewOrchestratorPolicyBridge(out.PolicyModule.BridgeProvider()),
		IdentityGate: bridges.NewOrchestratorIdentityBridge(out.IdentityModule.BridgeProvider()),
		Ecosystem:    eco, RBACMiddleware: mw.rbacMW, IdempotencyMiddleware: mw.idempMW,
		StrategyPlans:  bridges.NewOrchestratorStrategyPlanBridge(strategyPlanProvider(out)),
		ImageBuilder:   resolveImageBuilder(cfg, mw.resCfg, out),
		CIBuild:        &bridges.OrchestratorCIBuilder{Source: sourceBuildProvider(out), Cfg: cfg.Build},
		DockerRuntime:  bridges.NewOrchestratorDockerBridge(out.WorkloadModule.DockerBridgeProvider(), hop),
		AppSource:      bridges.NewOrchestratorAppSourceBridge(sourceBuildProvider(out), cfg.Build.MaxArchiveBytes, hop),
		RegistryLookup: bridges.NewOrchestratorRegistryLookupBridge(out.ImageSecModule.RegistryLookup(), hop),
		AppAudit:       bridges.OrchestratorAppAuditBridge{},
		OperationAudit: bridges.NewOrchestratorAuditBridge(out.AuditTrailModule, hop),
	})
}

func appCatalogProvider(out *PlatformServices) func() deploymentorchestrator.AppCatalogBridgeProvider {
	return func() deploymentorchestrator.AppCatalogBridgeProvider {
		if out.OrchestratorModule == nil {
			return nil
		}
		return out.OrchestratorModule.AppCatalogProvider()
	}
}

func registryUsageProvider(out *PlatformServices) func() deploymentorchestrator.RegistryUsageProvider {
	return func() deploymentorchestrator.RegistryUsageProvider {
		if out.OrchestratorModule == nil {
			return nil
		}
		return out.OrchestratorModule.RegistryUsageProvider()
	}
}

func wirePostBuildBridges(cfg *config.AppConfig, out *PlatformServices) {
	hop := time.Duration(max(1, cfg.SourceControl.VerifyTimeoutSeconds)) * time.Second
	appLookup := bridges.NewOrchestratorAppLookupBridge(appCatalogProvider(out), hop)
	out.CatalogModule.SetAppLookupBridge(appLookup)
	out.IdentityModule.SetOwnershipSource(bridges.NewIdentityServiceOwnership(out.CatalogModule.BridgeProvider()))
	wireRecordOwnership(out)
	bridges.WireProgressiveRollout(out.OrchestratorModule, out.DeploymentStrategiesModule)
	out.EnvironmentMgmtModule.SetEnvAppLookupBridge(appLookup)
	out.ObservabilityModule.SetAppLookupBridge(appLookup)
	out.IncidentModule.SetAppLookupBridge(appLookup)
	out.IncidentModule.SetOncallBridges(bridges.NewIncidentMemberBridge(out.IdentityModule), bridges.NewIncidentSecretsBridge(out.SecretsModule.Secrets(), hop), bridges.NewIncidentAuditBridge(out.AuditTrailModule, hop))
	out.SLOManagementModule.SetIncidentLookup(bridges.NewSLOIncidentBridge(out.IncidentModule))
	out.ObservabilityModule.SetDockerMetricsBridge(bridges.NewObservabilityDockerMetricsBridge(out.WorkloadModule.DockerBridgeProvider(), hop))
	out.ImageSecModule.SetRegistryUsageBridge(bridges.NewImageSecurityUsageBridge(registryUsageProvider(out), hop))
	out.PolicyModule.SetTerraformPlanBridge(bridges.NewPolicyTerraformPlanBridge(out.InfrastructureAsCodeModule.PlanBridge(), hop))
	out.InfrastructureAsCodeModule.SetPlanPolicyCheckBridge(bridges.NewIaCPolicyCheckBridge(out.PolicyModule.TFPCheckBridge(), hop))
}

func wireRecordOwnership(out *PlatformServices) {
	for category, source := range map[string]types.OwnershipSource{
		identityintegration.CategoryApplications:  out.OrchestratorModule.Ownership(),
		identityintegration.CategoryInfraProjects: out.InfrastructureAsCodeModule.Ownership(),
		identityintegration.CategorySLOs:          out.SLOManagementModule.Ownership(),
		identityintegration.CategoryTemplates:     out.TemplatesModule.Ownership(),
	} {
		out.IdentityModule.SetOwnershipSource(bridges.NewIdentityRecordOwnership(category, source))
	}
}

func deployRunProvider(out *PlatformServices) bridges.DeployRunProviderFunc {
	return func() deploymentorchestrator.DeployRunProvider {
		if out.OrchestratorModule == nil {
			return nil
		}
		return out.OrchestratorModule.RunProvider()
	}
}

func strategyPlanProvider(out *PlatformServices) bridges.PlanLookupProviderFunc {
	return func() deploymentstrategies.PlanLookupProvider {
		if out.DeploymentStrategiesModule == nil {
			return nil
		}
		return out.DeploymentStrategiesModule.PlanLookup()
	}
}

func sourceBuildProvider(out *PlatformServices) bridges.SourceBuildProvider {
	return func() sourcecontrolintegration.SourceBuild {
		if out.SourceControlModule == nil {
			return nil
		}
		sb, _ := out.SourceControlModule.SourceControl().(sourcecontrolintegration.SourceBuild)
		return sb
	}
}

func clusterCatalogProvider(out *PlatformServices) func() selfserviceprovisioning.ClusterCatalogBridgeProvider {
	return func() selfserviceprovisioning.ClusterCatalogBridgeProvider {
		if out.SelfServiceModule == nil {
			return nil
		}
		return out.SelfServiceModule.ClusterCatalogProvider()
	}
}

func buildModuleRegistry(s *PlatformServices) *Registry {
	return NewRegistry(
		s.RBACModule, s.AuditTrailModule, s.SecretsModule, s.IncidentModule, s.ObservabilityModule, s.RegimeModule, s.PolicyModule, s.GitOpsModule, s.WorkloadModule, s.CatalogModule, s.TemplatesModule,
		s.HealthModule, s.DRModule, s.ImageSecModule, s.IdentityModule, s.SelfServiceModule, s.AutoscalingModule,
		s.AutomatedRollbackModule, s.CostAllocationModule, s.DeploymentStrategiesModule, s.EnvironmentMgmtModule, s.SLOManagementModule, s.OrchestratorModule,
		s.InfrastructureAsCodeModule, s.SourceControlModule, s.MeshModule, s.RoutingModule, s.ServerDeploymentModule,
	)
}

func extractWorkerManager(mod *deploymentorchestrator.DeploymentOrchestratorModule) *infraorch.WorkerManager {
	if mod == nil {
		return nil
	}
	for _, lc := range mod.Lifecycles() {
		if wm, ok := lc.(*infraorch.WorkerManager); ok {
			return wm
		}
	}
	return nil
}

func RegisterAPIRoutes(mux *http.ServeMux, s *PlatformServices) {
	s.RBACModule.RegisterRoutes(mux)
	s.GitOpsModule.RegisterRoutes(mux)
	s.WorkloadModule.RegisterRoutes(mux)
	s.CatalogModule.RegisterRoutes(mux)
	s.SecretsModule.RegisterRoutes(mux)
	s.AuditTrailModule.RegisterRoutes(mux)
	s.IncidentModule.RegisterRoutes(mux)
	s.ObservabilityModule.RegisterRoutes(mux)
	s.RegimeModule.RegisterRoutes(mux)
	s.PolicyModule.RegisterRoutes(mux)
	s.DRModule.RegisterRoutes(mux)
	s.ImageSecModule.RegisterRoutes(mux)
	s.IdentityModule.RegisterRoutes(mux)
	s.SelfServiceModule.RegisterRoutes(mux)
	s.AutoscalingModule.RegisterRoutes(mux)
	s.AutomatedRollbackModule.RegisterRoutes(mux)
	s.CostAllocationModule.RegisterRoutes(mux)
	s.DeploymentStrategiesModule.RegisterRoutes(mux)
	s.EnvironmentMgmtModule.RegisterRoutes(mux)
	s.SLOManagementModule.RegisterRoutes(mux)
	s.OrchestratorModule.RegisterRoutes(mux)
	s.InfrastructureAsCodeModule.RegisterRoutes(mux)
	s.SourceControlModule.RegisterRoutes(mux)
	s.TemplatesModule.RegisterRoutes(mux)
	s.MeshModule.RegisterRoutes(mux)
	s.RoutingModule.RegisterRoutes(mux)
	s.ServerDeploymentModule.RegisterRoutes(mux)
	mux.HandleFunc("GET "+constants.EndpointOperationByID, s.OperationStatus)
	s.HealthModule.RegisterPublicRoutes(mux)
}

func RegisterAdminRoutes(mux *http.ServeMux, s *PlatformServices) {
	if s != nil && s.HealthModule != nil {
		s.HealthModule.RegisterAdminRoutes(mux)
	}
}

func StartAllLifecycles(ctx context.Context, s *PlatformServices) error {
	if s == nil || s.Registry == nil {
		return nil
	}
	var errs []error
	if s.RetentionLifecycle != nil {
		errs = append(errs, s.RetentionLifecycle.Start(ctx))
	}
	for _, lc := range s.Registry.Lifecycles() {
		if lc != nil {
			errs = append(errs, lc.Start(ctx))
		}
	}
	return errors.Join(errs...)
}

func RunOrchestrationWorkers(ctx context.Context, s *PlatformServices) error {
	workers := orchestrationWorkerLifecycles(s)
	if len(workers) == 0 {
		return fmt.Errorf("no orchestration worker lifecycles registered")
	}
	started := make([]kernel.Lifecycle, 0, len(workers))
	for _, w := range workers {
		if err := w.Start(ctx); err != nil {
			stopWorkerLifecycles(started)
			return err
		}
		started = append(started, w)
		if wm, ok := w.(*infraorch.WorkerManager); ok && !wm.Connected() {
			stopWorkerLifecycles(started)
			return fmt.Errorf("orchestration worker requires a configured temporal client")
		}
	}
	clearReady, err := markWorkersReady()
	if err != nil {
		stopWorkerLifecycles(started)
		return err
	}
	<-ctx.Done()
	clearReady()
	stopWorkerLifecycles(started)
	return nil
}

const workerReadyFileName = "orchestration-worker.ready"

func WorkerReadyFilePath() string {
	return filepath.Join(os.TempDir(), workerReadyFileName)
}

func RunLocalGitWorkers(ctx context.Context, s *PlatformServices) error {
	workers := sourceControlWorkerLifecycles(s)
	if len(workers) == 0 {
		return fmt.Errorf("no source-control worker lifecycles registered")
	}
	started := make([]kernel.Lifecycle, 0, len(workers))
	for _, w := range workers {
		if err := w.Start(ctx); err != nil {
			stopWorkerLifecycles(started)
			return err
		}
		started = append(started, w)
	}
	clearReady, err := markNamedWorkerReady("local-git-worker.ready")
	if err != nil {
		stopWorkerLifecycles(started)
		return err
	}
	<-ctx.Done()
	clearReady()
	stopWorkerLifecycles(started)
	return nil
}

func sourceControlWorkerLifecycles(s *PlatformServices) []kernel.Lifecycle {
	if s == nil || s.SourceControlModule == nil {
		return nil
	}
	return s.SourceControlModule.Lifecycles()
}

func markWorkersReady() (func(), error) {
	return markNamedWorkerReady(workerReadyFileName)
}

func markNamedWorkerReady(fileName string) (func(), error) {
	path := filepath.Join(os.TempDir(), fileName)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return nil, fmt.Errorf("write worker readiness file: %w", err)
	}
	return func() {
		if rmErr := os.Remove(path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			slog.Default().Warn("failed to remove worker readiness file", "path", path, "error", rmErr)
		}
	}, nil
}

func orchestrationWorkerLifecycles(s *PlatformServices) []kernel.Lifecycle {
	if s == nil {
		return nil
	}
	var out []kernel.Lifecycle
	if s.Registry != nil {
		for _, lc := range s.Registry.Lifecycles() {
			if _, ok := lc.(*infraorch.WorkerManager); ok {
				out = append(out, lc)
			}
		}
	}
	if len(out) == 0 && s.WorkerManager != nil {
		out = append(out, s.WorkerManager)
	}
	return out
}

func stopWorkerLifecycles(lifecycles []kernel.Lifecycle) {
	for _, w := range lifecycles {
		if w == nil {
			continue
		}
		if err := w.Stop(context.Background()); err != nil {
			slog.Default().Warn("failed to stop worker lifecycle", "lifecycle", w.Name(), "error", err)
		}
	}
}

func buildSLOManagementModule(db *sql.DB, cfg *config.AppConfig, mw sharedMiddleware, out *PlatformServices) error {
	sc := cfg.SLOManagement
	mod, err := slomanagement.BuildModule(slomanagement.ModuleDeps{
		DB:     db,
		Broker: mw.broker,
		PromQLConfig: slomanagement.PromQLConfig{BaseURL: cfg.Observability.PrometheusURL, BearerToken: sc.PromQL.BearerToken, RequestTimeout: time.Duration(sc.PromQL.TimeoutSeconds) * time.Second, Resilience: sloResilience(sc.PromQL.MaxConcurrentRequests, sc.PromQL.FailureThreshold, sc.PromQL.RecoveryTimeoutSeconds, sc.PromQL.HalfOpenMaxRequests),
			Tenant: func(ctx context.Context, tenantID string) (string, error) {
				return out.ObservabilityModule.PrometheusAddress(ctx, tenantID)
			},
			Guarded: resilience.NewEndpointHTTPClient(time.Duration(sc.PromQL.TimeoutSeconds)*time.Second, cfg.CentralizedObservability.AllowedPrivateCIDRs)},
		NotifierConfig:        sloNotifierFromConfig(cfg),
		PolicyConfig:          sloPolicyFromConfig(sc),
		RBACMiddleware:        mw.rbacMW,
		IdempotencyMiddleware: mw.idempMW,
	})
	if err != nil {
		return err
	}
	out.SLOManagementModule = mod
	return nil
}

func sloPolicyFromConfig(cfg config.SLOManagementConfig) slomanagement.PolicyConfig {
	freeze, hyst := cfg.FreezeThresholdPpm, cfg.AutoRecoveryHysteresisPpm
	return slomanagement.PolicyConfig{
		EvalIntervalSeconds: cfg.EvalIntervalSeconds, MinTrafficFloor: cfg.MinTrafficFloor, MinAbsoluteErrorCount: cfg.MinAbsoluteErrorCount,
		FreezeThresholdPpm: &freeze, AutoRecoveryHysteresisPpm: &hyst, OverrideMaxTTLSeconds: cfg.OverrideMaxTTLSeconds,
		Critical:         slomanagement.BurnWindowRule{BurnRateMilli: cfg.Critical.BurnRateMilli, LongWindowSeconds: cfg.Critical.LongWindowSeconds, ShortWindowSeconds: cfg.Critical.ShortWindowSeconds},
		Severe:           slomanagement.BurnWindowRule{BurnRateMilli: cfg.Severe.BurnRateMilli, LongWindowSeconds: cfg.Severe.LongWindowSeconds, ShortWindowSeconds: cfg.Severe.ShortWindowSeconds},
		Slow:             slomanagement.BurnWindowRule{BurnRateMilli: cfg.Slow.BurnRateMilli, LongWindowSeconds: cfg.Slow.LongWindowSeconds, ShortWindowSeconds: cfg.Slow.ShortWindowSeconds},
		DefaultPageLimit: cfg.DefaultPageLimit, MaxPageLimit: cfg.MaxPageLimit, DefaultFreezeMode: slomanagement.FreezeMode(cfg.DefaultFreezeMode), AllowedApproverRoles: cfg.AllowedApproverRoles,
	}
}

func sloNotifierFromConfig(appCfg *config.AppConfig) slomanagement.NotifierConfig {
	n := appCfg.SLOManagement.Notifier
	pdKey, jiraURL, jiraToken := n.PagerDutyRoutingKey, n.JiraEndpoint, n.JiraAPIToken
	if pdKey == "" {
		pdKey = appCfg.Rollback.Notify.RoutingKey
	}
	if jiraURL == "" {
		jiraURL = appCfg.RBAC.JiraEndpoint
	}
	if jiraToken == "" {
		jiraToken = appCfg.RBAC.JiraAPIToken
	}
	return slomanagement.NotifierConfig{
		PagerDutyEndpoint: n.PagerDutyEndpoint, PagerDutyRoutingKey: pdKey, JiraEndpoint: jiraURL, JiraAPIToken: jiraToken,
		JiraProjectKey: n.JiraProjectKey, RequestTimeout: time.Duration(n.TimeoutSeconds) * time.Second,
		Resilience: sloResilience(n.MaxConcurrentRequests, n.FailureThreshold, n.RecoveryTimeoutSeconds, n.HalfOpenMaxRequests),
	}
}

func sloResilience(maxConc, failThresh, recSec, halfOpen int) resilience.ResilienceConfig {
	base := resilience.DefaultResilienceConfig()
	base.MaxConcurrentRequests = maxConc
	base.FailureThreshold = failThresh
	base.RecoveryTimeout = time.Duration(recSec) * time.Second
	base.HalfOpenMaxRequests = halfOpen
	return base
}
