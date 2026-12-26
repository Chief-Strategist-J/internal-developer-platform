/*
ALGORITHM & ARCHITECTURE BLUEPRINT: COMPOSITION ROOT MAIN ENTRYPOINT (L-02, C.6)

 1. Role:
    - Delegates module assembly to app.BuildPlatformServices, binds orchestration step/process
    contracts to WorkerManager, registers HTTP routes, and dispatches operational CLI roles
    (including dr-ctl and orchestration-worker).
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
	"internal-developer-platform/src/infra/chassis"
)

type AppServices = app.PlatformServices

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
		{Name: "temporal", Criticality: chassis.CriticalitySoft},
	}
}

func serviceContracts() chassis.ServiceContracts {
	return chassis.ServiceContracts{ApiSchemas: []string{"src/api/contracts/openapi/v1.yaml"}}
}

func buildAppServices(deps chassis.Dependencies) (*AppServices, error) {
	out, err := app.BuildPlatformServices(deps.DB, deps.Config)
	if err != nil {
		return nil, err
	}
	out.Registry.BindOrchestration(out.WorkerManager)
	return out, nil
}

func registerAppAPIRoutes(mux *http.ServeMux, s *AppServices) {
	app.RegisterAPIRoutes(mux, s)
}

func registerAppAdminRoutes(mux *http.ServeMux, s *AppServices) {
	app.RegisterAdminRoutes(mux, s)
}

func startAppWorkers(ctx context.Context, s *AppServices) error {
	return app.StartAllLifecycles(ctx, s)
}

func executeAppCommand(ctx context.Context, command string, args []string, s *AppServices) (int, bool) {
	if command == "dr-ctl" || command == "dr" {
		return s.DRModule.ExecuteCLI(ctx, args), true
	}
	if command == "orchestration-worker" {
		if err := app.RunOrchestrationWorkers(ctx, s); err != nil {
			fmt.Fprintf(os.Stderr, "orchestration-worker failed: %v\n", err)
			return chassis.ExitDependency, true
		}
		return chassis.ExitSuccess, true
	}
	if command == "local-git-worker" {
		if err := app.RunLocalGitWorkers(ctx, s); err != nil {
			fmt.Fprintf(os.Stderr, "local-git-worker failed: %v\n", err)
			return chassis.ExitDependency, true
		}
		return chassis.ExitSuccess, true
	}
	fmt.Fprintf(os.Stderr, "unknown operational command: %s\n", command)
	return chassis.ExitUsage, true
}
