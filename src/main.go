/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COMPOSITION ROOT MAIN ENTRYPOINT (L-02, C.6)

 1. Role:
    - Constructs all 9 active feature modules via their BuildModule constructors in dependency order.
    - Binds the kernel authz.Authorizer capability and wires all cross-feature X-03 bridges.
    - Starts every registered kernel.Lifecycle from StartBackgroundWorkers (G-11, P3-1).
 2. Invariants:
    - Zero goroutine spawns or time.NewTicker calls in BuildServices (G-11).
    - Zero comments below this header.
*/
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"internal-developer-platform/src/app"
	"internal-developer-platform/src/app/bridges"
	automatedrollback "internal-developer-platform/src/features/automated-rollback"
	autoscaling "internal-developer-platform/src/features/autoscaling"
	costallocation "internal-developer-platform/src/features/cost-allocation"
	deploymentorchestrator "internal-developer-platform/src/features/deployment-orchestrator"
	deploymentstrategies "internal-developer-platform/src/features/deployment-strategies"
	disasterrecovery "internal-developer-platform/src/features/disaster-recovery"
	environmentmanagement "internal-developer-platform/src/features/environment-management"
	gitopsreconciliation "internal-developer-platform/src/features/gitops-reconciliation"
	healthchecks "internal-developer-platform/src/features/health-checks"
	identityintegration "internal-developer-platform/src/features/identity-integration"
	imagesecurity "internal-developer-platform/src/features/image-security"
	infrastructureascode "internal-developer-platform/src/features/infrastructure-as-code"
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	platformregime "internal-developer-platform/src/features/platform-regime"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	slomanagement "internal-developer-platform/src/features/slo-management"
	"internal-developer-platform/src/infra/chassis"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type AppServices struct {
	Registry                   *app.Registry
	Bindings                   app.CapabilityBindings
	RBACModule                 *rbac.RBACModule
	GitOpsModule               *gitopsreconciliation.GitOpsModule
	WorkloadModule             *kubernetesworkloadprovisioning.WorkloadModule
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
}

func main() {
	os.Exit(chassis.Run(describeService(), os.Args[1:], os.Environ()))
}

func describeService() chassis.ServiceSpec[*AppServices] {
	return chassis.ServiceSpec[*AppServices]{
		Identity:               serviceIdentity,
		Needs:                  serviceNeeds,
		DependsOn:              serviceDependsOn,
		Contracts:              serviceContracts,
		BuildServices:          buildAppServices,
		RegisterApiRoutes:      registerAppAPIRoutes,
		RegisterAdminRoutes:    registerAppAdminRoutes,
		StartBackgroundWorkers: startAppWorkers,
		ExecuteCommand:         executeAppCommand,
	}
}

func serviceIdentity() chassis.Identity {
	return chassis.Identity{Name: "internal-developer-platform", Team: "platform-core", Tier: "tier-1", Version: "1.0.0"}
}

func serviceNeeds() chassis.InfrastructureNeeds {
	return chassis.InfrastructureNeeds{Database: true, Redis: true}
}

func serviceDependsOn() []chassis.DownstreamDependency {
	return []chassis.DownstreamDependency{
		{Name: "kubernetes-api", Criticality: chassis.CriticalitySoft},
		{Name: "argocd-server", Criticality: chassis.CriticalitySoft},
	}
}

func serviceContracts() chassis.ServiceContracts {
	return chassis.ServiceContracts{ApiSchemas: []string{"contracts/openapi/v1.yaml"}}
}

func buildAppServices(deps chassis.Dependencies) (*AppServices, error) {
	if deps.DB == nil {
		return nil, fmt.Errorf("database connection is required for production persistence")
	}
	resConfig := resilience.DefaultResilienceConfig()
	idempMW := middleware.NewIdempotencyMiddlewareWithStores(deps.DB, deps.Config.Redis.Address, deps.Config.API)
	rbacMod := rbac.BuildModule(rbac.ModuleDeps{DB: deps.DB, Config: deps.Config, IdempotencyMiddleware: idempMW})
	bindings := app.CapabilityBindings{Authorizer: rbacMod.Authorizer()}
	rbacMW := middleware.NewRBACMiddleware(bindings.Authorizer).WithServerPolicy(deps.Config)
	out := &AppServices{Bindings: bindings, RBACModule: rbacMod}
	buildCoreDomainModules(deps, resConfig, rbacMW, idempMW, out)
	buildDeliveryModules(deps, resConfig, rbacMW, idempMW, out)
	if err := buildSLOManagementModule(deps, rbacMW, idempMW, out); err != nil {
		return nil, err
	}
	buildOrchestratorModule(deps, resConfig, rbacMW, idempMW, out)
	out.InfrastructureAsCodeModule = infrastructureascode.BuildModule(infrastructureascode.ModuleDeps{
		DB: deps.DB, Config: deps.Config, ResilienceCfg: resConfig, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
	})
	out.Registry = buildModuleRegistry(out)
	return out, nil
}

func buildCoreDomainModules(deps chassis.Dependencies, resCfg resilience.ResilienceConfig, rbacMW *middleware.RBACMiddleware, idempMW *middleware.IdempotencyMiddleware, out *AppServices) {
	regimeBaseline := platformregime.DefaultBaselinePolicyConfig()
	out.RegimeModule = platformregime.BuildModule(platformregime.ModuleDeps{DB: deps.DB, Baseline: &regimeBaseline, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW})
	out.PolicyModule = policyascode.BuildModule(policyascode.ModuleDeps{DB: deps.DB, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW})
	out.ImageSecModule = imagesecurity.BuildModule(imagesecurity.ModuleDeps{DB: deps.DB, Config: deps.Config, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW})
	out.IdentityModule = identityintegration.BuildModule(identityintegration.ModuleDeps{
		DB: deps.DB, Config: deps.Config, DirectoryBaseURL: deps.Config.Identity.DirectoryBaseURL, WIFBaseURL: deps.Config.Identity.WIFBaseURL,
		GitHostBaseURL: deps.Config.Identity.GitHostBaseURL, BearerToken: deps.Config.Identity.ClientBearerToken,
		DownstreamRevoker: bridges.NewIdentityRBACRevocationBridge(out.RBACModule.RevocationProvider()), RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
	})
	out.CatalogModule = servicecatalog.BuildModule(servicecatalog.ModuleDeps{DB: deps.DB, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW})
	out.HealthModule = healthchecks.BuildModule(deps.DB)
	out.DRModule = disasterrecovery.BuildModule(disasterrecovery.ModuleDeps{DB: deps.DB, Config: deps.Config, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW})
}

func buildDeliveryModules(deps chassis.Dependencies, resCfg resilience.ResilienceConfig, rbacMW *middleware.RBACMiddleware, idempMW *middleware.IdempotencyMiddleware, out *AppServices) {
	out.GitOpsModule = gitopsreconciliation.BuildModule(gitopsreconciliation.ModuleDeps{
		DB: deps.DB, Config: deps.Config, ResilienceCfg: resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
		TaskLeasePort: bridges.NewGitopsRBACBridge(out.RBACModule.BridgeProvider()),
	})
	out.WorkloadModule = kubernetesworkloadprovisioning.BuildModule(kubernetesworkloadprovisioning.ModuleDeps{
		DB: deps.DB, Config: deps.Config, ResilienceCfg: resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
		AsyncDriftPort: bridges.NewWorkloadRBACBridge(out.RBACModule.BridgeProvider()), RegimeGuard: bridges.NewWorkloadRegimeBridge(out.RegimeModule.BridgeProvider()),
		PolicyGuard: bridges.NewWorkloadPolicyBridge(out.PolicyModule.BridgeProvider()), ImageSecGuard: bridges.NewWorkloadImageSecurityBridge(out.ImageSecModule.BridgeProvider()),
		IdentityGuard: bridges.NewWorkloadIdentityBridge(out.IdentityModule.BridgeProvider()),
	})
	out.SelfServiceModule = selfserviceprovisioning.BuildModule(selfserviceprovisioning.ModuleDeps{
		DB: deps.DB, RedisAddr: deps.Config.Redis.Address, ResilienceCfg: resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
	})
	out.AutoscalingModule = autoscaling.BuildModule(autoscaling.ModuleDeps{RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW})
	out.DeploymentStrategiesModule = deploymentstrategies.BuildModule(deploymentstrategies.ModuleDeps{
		DB: deps.DB, Config: deps.Config, ResilienceCfg: resCfg, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
		DRGuard: bridges.NewDeploymentDRBridge(out.DRModule.BridgeProvider()),
	})
	buildRollbackCostAndEnvModules(deps, rbacMW, idempMW, out)
}

func buildRollbackCostAndEnvModules(deps chassis.Dependencies, rbacMW *middleware.RBACMiddleware, idempMW *middleware.IdempotencyMiddleware, out *AppServices) {
	out.AutomatedRollbackModule = automatedrollback.BuildModule(automatedrollback.ModuleDeps{
		DB: deps.DB, Config: deps.Config, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
	})
	out.CostAllocationModule = costallocation.BuildModule(costallocation.ModuleDeps{
		DB: deps.DB, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW, CatalogBridge: bridges.NewCostCatalogBridge(out.CatalogModule.BridgeProvider()),
		OperatorTenantID: deps.Config.CostAllocation.OperatorTenantID,
	})
	out.EnvironmentMgmtModule = environmentmanagement.BuildModule(environmentmanagement.ModuleDeps{
		DB: deps.DB, Config: deps.Config, BillingBridge: bridges.NewEnvCostBridge(out.CostAllocationModule.BridgeProvider()),
		AttestationBridge: bridges.NewEnvImageSecurityBridge(out.ImageSecModule.BridgeProvider()),
		RBACMiddleware:    rbacMW, IdempotencyMiddleware: idempMW,
	})
}

func buildOrchestratorModule(deps chassis.Dependencies, resCfg resilience.ResilienceConfig, rbacMW *middleware.RBACMiddleware, idempMW *middleware.IdempotencyMiddleware, out *AppServices) {
	eco := &bridges.OrchestratorEcosystemBridge{
		Regime: out.RegimeModule.BridgeProvider(), DR: out.DRModule.BridgeProvider(), Health: out.HealthModule.BridgeProvider(),
		Catalog: out.CatalogModule.BridgeProvider(), Environment: out.EnvironmentMgmtModule.BridgeProvider(),
		Provisioning: out.SelfServiceModule.BridgeProvider(), Workload: out.WorkloadModule.BridgeProvider(),
		GitOps: out.GitOpsModule.BridgeProvider(), Strategies: out.DeploymentStrategiesModule.BridgeProvider(),
		Autoscaling: out.AutoscalingModule.BridgeProvider(), Cost: out.CostAllocationModule.BridgeProvider(),
		Rollback: out.AutomatedRollbackModule.BridgeProvider(), SLO: out.SLOManagementModule.BridgeProvider(),
	}
	out.OrchestratorModule = deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
		DB: deps.DB, Config: deps.Config, ResilienceCfg: resCfg,
		SecurityGate: bridges.NewOrchestratorImageSecurityBridge(out.ImageSecModule.BridgeProvider()),
		PolicyGate:   bridges.NewOrchestratorPolicyBridge(out.PolicyModule.BridgeProvider()),
		IdentityGate: bridges.NewOrchestratorIdentityBridge(out.IdentityModule.BridgeProvider()),
		Ecosystem:    eco, RBACMiddleware: rbacMW, IdempotencyMiddleware: idempMW,
	})
}

func buildModuleRegistry(s *AppServices) *app.Registry {
	return app.NewRegistry(
		s.RBACModule, s.RegimeModule, s.PolicyModule, s.GitOpsModule, s.WorkloadModule, s.CatalogModule,
		s.HealthModule, s.DRModule, s.ImageSecModule, s.IdentityModule, s.SelfServiceModule, s.AutoscalingModule,
		s.AutomatedRollbackModule, s.CostAllocationModule, s.DeploymentStrategiesModule, s.EnvironmentMgmtModule, s.SLOManagementModule, s.OrchestratorModule,
		s.InfrastructureAsCodeModule,
	)
}

func registerAppAPIRoutes(mux *http.ServeMux, s *AppServices) {
	s.RBACModule.RegisterRoutes(mux)
	s.GitOpsModule.RegisterRoutes(mux)
	s.WorkloadModule.RegisterRoutes(mux)
	s.CatalogModule.RegisterRoutes(mux)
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
	s.HealthModule.RegisterPublicRoutes(mux)
}

func registerAppAdminRoutes(mux *http.ServeMux, s *AppServices) {
	s.HealthModule.RegisterAdminRoutes(mux)
}

func startAppWorkers(ctx context.Context, s *AppServices) {
	if s.Registry != nil {
		for _, lc := range s.Registry.Lifecycles() {
			startLifecycle(ctx, lc)
		}
	}
}

func executeAppCommand(ctx context.Context, command string, args []string, s *AppServices) (int, bool) {
	if command == "dr-ctl" || command == "dr" {
		return s.DRModule.ExecuteCLI(ctx, args), true
	}
	fmt.Fprintf(os.Stderr, "unknown operational command: %s\n", command)
	return 2, true
}

func startLifecycle(ctx context.Context, lc kernel.Lifecycle) {
	if lc == nil {
		return
	}
	_ = lc.Start(ctx)
}

func buildSLOManagementModule(deps chassis.Dependencies, rbacMW *middleware.RBACMiddleware, idempMW *middleware.IdempotencyMiddleware, out *AppServices) error {
	cfg := deps.Config.SLOManagement
	mod, err := slomanagement.BuildModule(slomanagement.ModuleDeps{
		DB:                    deps.DB,
		PromQLConfig:          slomanagement.PromQLConfig{BaseURL: deps.Config.Observability.PrometheusURL, BearerToken: cfg.PromQL.BearerToken, RequestTimeout: time.Duration(cfg.PromQL.TimeoutSeconds) * time.Second, Resilience: sloResilience(cfg.PromQL.MaxConcurrentRequests, cfg.PromQL.FailureThreshold, cfg.PromQL.RecoveryTimeoutSeconds, cfg.PromQL.HalfOpenMaxRequests)},
		NotifierConfig:        sloNotifierFromConfig(deps.Config),
		PolicyConfig:          sloPolicyFromConfig(cfg),
		RBACMiddleware:        rbacMW,
		IdempotencyMiddleware: idempMW,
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
