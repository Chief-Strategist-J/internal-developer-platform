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

	"internal-developer-platform/src/app"
	"internal-developer-platform/src/app/bridges"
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
	kubernetesworkloadprovisioning "internal-developer-platform/src/features/kubernetes-workload-provisioning"
	platformregime "internal-developer-platform/src/features/platform-regime"
	policyascode "internal-developer-platform/src/features/policy-as-code"
	rbac "internal-developer-platform/src/features/role-based-access-control"
	selfserviceprovisioning "internal-developer-platform/src/features/self-service-provisioning"
	servicecatalog "internal-developer-platform/src/features/service-catalog"
	"internal-developer-platform/src/infra/chassis"
	"internal-developer-platform/src/infra/clients/resilience"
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
	CostAllocationModule       *costallocation.CostAllocationModule
	DeploymentStrategiesModule *deploymentstrategies.DeploymentStrategiesModule
	EnvironmentMgmtModule      *environmentmanagement.EnvironmentManagementModule
	OrchestratorModule         *deploymentorchestrator.DeploymentOrchestratorModule
}

func main() {
	os.Exit(chassis.Run(describeService(), os.Args[1:], os.Environ()))
}

func describeService() chassis.ServiceSpec {
	return chassis.ServiceSpec{
		Identity: func() chassis.Identity {
			return chassis.Identity{
				Name:    "internal-developer-platform",
				Team:    "platform-core",
				Tier:    "tier-1",
				Version: "1.0.0",
			}
		},
		Needs: func() chassis.InfrastructureNeeds {
			return chassis.InfrastructureNeeds{
				Database: true,
				Redis:    true,
				Producer: false,
				Consumer: false,
				Flags:    false,
			}
		},
		DependsOn: func() []chassis.DownstreamDependency {
			return []chassis.DownstreamDependency{
				{Name: "kubernetes-api", Criticality: chassis.CriticalitySoft},
				{Name: "argocd-server", Criticality: chassis.CriticalitySoft},
			}
		},
		Contracts: func() chassis.ServiceContracts {
			return chassis.ServiceContracts{
				ApiSchemas:     []string{"contracts/openapi/v1.yaml"},
				ProducedTopics: nil,
				ConsumedTopics: nil,
			}
		},
		BuildServices: func(deps chassis.Dependencies) (interface{}, error) {
			if deps.DB == nil {
				return nil, fmt.Errorf("database connection is required for production persistence")
			}

			resConfig := resilience.DefaultResilienceConfig()
			idempotencyMW := middleware.NewIdempotencyMiddlewareWithStores(deps.DB, deps.Config.Redis.Address, deps.Config.API)
			rbacMod := rbac.BuildModule(rbac.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				IdempotencyMiddleware: idempotencyMW,
			})
			bindings := app.CapabilityBindings{
				Authorizer: rbacMod.Authorizer(),
			}
			rbacMW := middleware.NewRBACMiddleware(bindings.Authorizer)

			regimeBaseline := platformregime.DefaultBaselinePolicyConfig()

			regimeMod := platformregime.BuildModule(platformregime.ModuleDeps{
				DB:                    deps.DB,
				Baseline:              &regimeBaseline,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})
			policyMod := policyascode.BuildModule(policyascode.ModuleDeps{
				DB:                    deps.DB,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})

			gitopsBridge := bridges.NewGitopsRBACBridge(rbacMod.BridgeProvider())
			workloadRBACBridge := bridges.NewWorkloadRBACBridge(rbacMod.BridgeProvider())
			workloadRegimeBridge := bridges.NewWorkloadRegimeBridge(regimeMod.BridgeProvider())
			workloadPolicyBridge := bridges.NewWorkloadPolicyBridge(policyMod.BridgeProvider())
			imageSecMod := imagesecurity.BuildModule(imagesecurity.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})
			identityRBACBridge := bridges.NewIdentityRBACRevocationBridge(rbacMod.RevocationProvider())
			identityMod := identityintegration.BuildModule(identityintegration.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				DirectoryBaseURL:      deps.Config.Identity.DirectoryBaseURL,
				WIFBaseURL:            deps.Config.Identity.WIFBaseURL,
				GitHostBaseURL:        deps.Config.Identity.GitHostBaseURL,
				BearerToken:           deps.Config.Identity.ClientBearerToken,
				DownstreamRevoker:     identityRBACBridge,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})
			workloadImageSecBridge := bridges.NewWorkloadImageSecurityBridge(imageSecMod.BridgeProvider())
			workloadIdentityBridge := bridges.NewWorkloadIdentityBridge(identityMod.BridgeProvider())

			gitopsMod := gitopsreconciliation.BuildModule(gitopsreconciliation.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				ResilienceCfg:         resConfig,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
				TaskLeasePort:         gitopsBridge,
			})
			workloadMod := kubernetesworkloadprovisioning.BuildModule(kubernetesworkloadprovisioning.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				ResilienceCfg:         resConfig,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
				AsyncDriftPort:        workloadRBACBridge,
				RegimeGuard:           workloadRegimeBridge,
				PolicyGuard:           workloadPolicyBridge,
				ImageSecGuard:         workloadImageSecBridge,
				IdentityGuard:         workloadIdentityBridge,
			})
			catalogMod := servicecatalog.BuildModule(servicecatalog.ModuleDeps{
				DB:                    deps.DB,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})
			healthMod := healthchecks.BuildModule()
			drMod := disasterrecovery.BuildModule(disasterrecovery.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})

			selfServiceMod := selfserviceprovisioning.BuildModule(selfserviceprovisioning.ModuleDeps{
				DB:                    deps.DB,
				RedisAddr:             deps.Config.Redis.Address,
				ResilienceCfg:         resConfig,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})

			autoscalingMod := autoscaling.BuildModule(autoscaling.ModuleDeps{
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})

			deploymentDRBridge := bridges.NewDeploymentDRBridge(drMod.BridgeProvider())

			deploymentStrategiesMod := deploymentstrategies.BuildModule(deploymentstrategies.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				ResilienceCfg:         resConfig,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
				DRGuard:               deploymentDRBridge,
			})

			costCatalogBridge := bridges.NewCostCatalogBridge(catalogMod.BridgeProvider())

			costAllocationMod := costallocation.BuildModule(costallocation.ModuleDeps{
				DB:                    deps.DB,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
				CatalogBridge:         costCatalogBridge,
			})

			envMgmtMod := environmentmanagement.BuildModule(environmentmanagement.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})

			orchestratorSecurityBridge := bridges.NewOrchestratorImageSecurityBridge(imageSecMod.BridgeProvider())
			orchestratorIdentityBridge := bridges.NewOrchestratorIdentityBridge(identityMod.BridgeProvider())
			orchestratorPolicyBridge := bridges.NewOrchestratorPolicyBridge(policyMod.BridgeProvider())
			orchestratorEcosystemBridge := &bridges.OrchestratorEcosystemBridge{
				Regime:       regimeMod.BridgeProvider(),
				DR:           drMod.BridgeProvider(),
				Health:       healthMod.BridgeProvider(),
				Catalog:      catalogMod.BridgeProvider(),
				Environment:  envMgmtMod.BridgeProvider(),
				Provisioning: selfServiceMod.BridgeProvider(),
				Workload:     workloadMod.BridgeProvider(),
				GitOps:       gitopsMod.BridgeProvider(),
				Strategies:   deploymentStrategiesMod.BridgeProvider(),
				Autoscaling:  autoscalingMod.BridgeProvider(),
				Cost:         costAllocationMod.BridgeProvider(),
			}
			orchestratorMod := deploymentorchestrator.BuildModule(deploymentorchestrator.ModuleDeps{
				DB:                    deps.DB,
				Config:                deps.Config,
				ResilienceCfg:         resConfig,
				SecurityGate:          orchestratorSecurityBridge,
				PolicyGate:            orchestratorPolicyBridge,
				IdentityGate:          orchestratorIdentityBridge,
				Ecosystem:             orchestratorEcosystemBridge,
				RBACMiddleware:        rbacMW,
				IdempotencyMiddleware: idempotencyMW,
			})

			registry := app.NewRegistry(
				rbacMod,
				regimeMod,
				policyMod,
				gitopsMod,
				workloadMod,
				catalogMod,
				healthMod,
				drMod,
				imageSecMod,
				identityMod,
				selfServiceMod,
				autoscalingMod,
				deploymentStrategiesMod,
				costAllocationMod,
				envMgmtMod,
				orchestratorMod,
			)

			return &AppServices{
				Registry:                   registry,
				Bindings:                   bindings,
				RBACModule:                 rbacMod,
				GitOpsModule:               gitopsMod,
				WorkloadModule:             workloadMod,
				RegimeModule:               regimeMod,
				PolicyModule:               policyMod,
				CatalogModule:              catalogMod,
				HealthModule:               healthMod,
				DRModule:                   drMod,
				ImageSecModule:             imageSecMod,
				IdentityModule:             identityMod,
				SelfServiceModule:          selfServiceMod,
				AutoscalingModule:          autoscalingMod,
				CostAllocationModule:       costAllocationMod,
				DeploymentStrategiesModule: deploymentStrategiesMod,
				EnvironmentMgmtModule:      envMgmtMod,
				OrchestratorModule:         orchestratorMod,
			}, nil
		},
		RegisterApiRoutes: func(mux *http.ServeMux, services interface{}) {
			appServices := services.(*AppServices)
			appServices.RBACModule.RegisterRoutes(mux)
			appServices.GitOpsModule.RegisterRoutes(mux)
			appServices.WorkloadModule.RegisterRoutes(mux)
			appServices.CatalogModule.RegisterRoutes(mux)
			appServices.RegimeModule.RegisterRoutes(mux)
			appServices.PolicyModule.RegisterRoutes(mux)
			appServices.DRModule.RegisterRoutes(mux)
			appServices.ImageSecModule.RegisterRoutes(mux)
			appServices.IdentityModule.RegisterRoutes(mux)
			appServices.SelfServiceModule.RegisterRoutes(mux)
			appServices.AutoscalingModule.RegisterRoutes(mux)
			appServices.CostAllocationModule.RegisterRoutes(mux)
			appServices.DeploymentStrategiesModule.RegisterRoutes(mux)
			appServices.EnvironmentMgmtModule.RegisterRoutes(mux)
			appServices.OrchestratorModule.RegisterRoutes(mux)
			appServices.HealthModule.RegisterPublicRoutes(mux)
		},
		RegisterAdminRoutes: func(mux *http.ServeMux, services interface{}) {
			appServices := services.(*AppServices)
			appServices.HealthModule.RegisterAdminRoutes(mux)
		},
		StartBackgroundWorkers: func(ctx context.Context, services interface{}) {
			appServices := services.(*AppServices)
			if appServices.Registry != nil {
				for _, lc := range appServices.Registry.Lifecycles() {
					startLifecycle(ctx, lc)
				}
			}
		},
		ExecuteCommand: func(ctx context.Context, command string, args []string, services interface{}) (int, bool) {
			appServices := services.(*AppServices)
			switch command {
			case "dr-ctl", "dr":
				return appServices.DRModule.ExecuteCLI(ctx, args), true
			default:
				fmt.Fprintf(os.Stderr, "unknown operational command: %s\n", command)
				return 2, true
			}
		},
	}
}

func startLifecycle(ctx context.Context, lc kernel.Lifecycle) {
	if lc == nil {
		return
	}
	_ = lc.Start(ctx)
}
