/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEDICATED ORCHESTRATION WORKER ENTRYPOINT (H-74, H-77)

 1. Role:
    - Dedicated process-role entrypoint for orchestration-worker, executing Temporal priority-class
    workers and M-04 wrapped step handlers via src/infra/chassis and src/app composition wiring.
 2. Invariants:
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
    - Zero os.Getenv calls (CFG-01); zero raw goroutines (OB-50).
*/
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"internal-developer-platform/src/app"
	"internal-developer-platform/src/infra/chassis"
	"internal-developer-platform/src/infra/config"
)

func main() {
	os.Exit(chassis.Run(describeWorkerService(), normalizeWorkerArgs(os.Args[1:]), os.Environ()))
}

func normalizeWorkerArgs(args []string) []string {
	if len(args) == 0 {
		return []string{"orchestration-worker"}
	}
	return args
}

func describeWorkerService() chassis.ServiceSpec[*app.PlatformServices] {
	return chassis.ServiceSpec[*app.PlatformServices]{
		Identity:               workerIdentity,
		Needs:                  workerNeeds,
		DependsOn:              workerDependsOn,
		Contracts:              workerContracts,
		BuildServices:          buildWorkerServices,
		RegisterAdminRoutes:    registerWorkerAdminRoutes,
		StartBackgroundWorkers: startWorkerBackground,
		ExecuteCommand:         executeWorkerCommand,
	}
}

func workerIdentity() chassis.Identity {
	return chassis.Identity{Name: "orchestration-worker", Team: "platform-core", Tier: "tier-1", Version: "1.0.0"}
}

func workerNeeds() chassis.InfrastructureNeeds {
	return chassis.InfrastructureNeeds{Database: true, Redis: true}
}

func workerDependsOn() []chassis.DownstreamDependency {
	return []chassis.DownstreamDependency{
		{Name: "temporal", Criticality: chassis.CriticalityHard},
		{Name: "kubernetes-api", Criticality: chassis.CriticalitySoft},
		{Name: "argocd-server", Criticality: chassis.CriticalitySoft},
	}
}

func workerContracts() chassis.ServiceContracts {
	return chassis.ServiceContracts{ApiSchemas: []string{"src/api/contracts/openapi/deployment-orchestrator/v1/openapi.yaml"}}
}

func buildWorkerServices(deps chassis.Dependencies) (*app.PlatformServices, error) {
	if err := validateWorkerTemporalConfig(deps.Config); err != nil {
		return nil, err
	}
	out, err := app.BuildPlatformServices(deps.DB, deps.Config)
	if err != nil {
		return nil, err
	}
	out.Registry.BindOrchestration(out.WorkerManager)
	return out, nil
}

func validateWorkerTemporalConfig(cfg *config.AppConfig) error {
	if cfg == nil {
		return fmt.Errorf("configuration is required for orchestration-worker")
	}
	if !cfg.Temporal.Enabled {
		return fmt.Errorf("temporal orchestration is disabled by configuration")
	}
	return nil
}

func registerWorkerAdminRoutes(mux *http.ServeMux, s *app.PlatformServices) {
	app.RegisterAdminRoutes(mux, s)
}

func startWorkerBackground(ctx context.Context, s *app.PlatformServices) error {
	if s == nil || s.WorkerManager == nil {
		return nil
	}
	return s.WorkerManager.Start(ctx)
}

func executeWorkerCommand(ctx context.Context, command string, _ []string, s *app.PlatformServices) (int, bool) {
	if command != "orchestration-worker" {
		fmt.Fprintf(os.Stderr, "unknown worker command: %s\n", command)
		return chassis.ExitUsage, true
	}
	if err := app.RunOrchestrationWorkers(ctx, s); err != nil {
		fmt.Fprintf(os.Stderr, "orchestration-worker failed: %v\n", err)
		return chassis.ExitDependency, true
	}
	return chassis.ExitSuccess, true
}
