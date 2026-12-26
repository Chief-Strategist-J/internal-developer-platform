/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEDICATED LOCAL GIT WORKER ENTRYPOINT (5.G, OB-50)

 1. Role:
    - Dedicated process-role entrypoint for local-git-worker, executing LocalGitWorkerLifecycle, WebhookInboxLifecycle, OutboxRelayLifecycle, and ReconciliationLifecycle.
 2. Invariants:
    - Every function <= 30 non-blank lines, <= 5 parameters; zero inline comments below header.
    - Zero os.Getenv calls (CFG-01); zero raw goroutines (OB-50).
*/
package main

import (
	"context"
	"net/http"
	"os"

	"internal-developer-platform/src/app"
	"internal-developer-platform/src/infra/chassis"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

func main() {
	os.Exit(chassis.Run(describeLocalGitWorkerService(), normalizeWorkerArgs(os.Args[1:]), os.Environ()))
}

func normalizeWorkerArgs(args []string) []string {
	if len(args) == 0 {
		return []string{"local-git-worker"}
	}
	return args
}

func describeLocalGitWorkerService() chassis.ServiceSpec[*app.PlatformServices] {
	return chassis.ServiceSpec[*app.PlatformServices]{
		Identity:               localGitWorkerIdentity,
		Needs:                  localGitWorkerNeeds,
		DependsOn:              localGitWorkerDependsOn,
		Contracts:              localGitWorkerContracts,
		BuildServices:          buildLocalGitWorkerServices,
		RegisterAdminRoutes:    registerLocalGitAdminRoutes,
		StartBackgroundWorkers: startLocalGitWorkerBackground,
		ExecuteCommand:         executeLocalGitWorkerCommand,
	}
}

func localGitWorkerIdentity() chassis.Identity {
	return chassis.Identity{Name: "local-git-worker", Team: "platform-core", Tier: "tier-1", Version: "1.0.0"}
}

func localGitWorkerNeeds() chassis.InfrastructureNeeds {
	return chassis.InfrastructureNeeds{Database: true, Redis: true}
}

func localGitWorkerDependsOn() []chassis.DownstreamDependency {
	return []chassis.DownstreamDependency{
		{Name: "github-api", Criticality: chassis.CriticalitySoft},
	}
}

func localGitWorkerContracts() chassis.ServiceContracts {
	return chassis.ServiceContracts{ApiSchemas: []string{"src/api/contracts/openapi/source-control-integration/v1/openapi.yaml"}}
}

func buildLocalGitWorkerServices(deps chassis.Dependencies) (*app.PlatformServices, error) {
	return app.BuildPlatformServices(deps.DB, deps.Config)
}

func registerLocalGitAdminRoutes(mux *http.ServeMux, s *app.PlatformServices) {
	app.RegisterAdminRoutes(mux, s)
}

func startLocalGitWorkerBackground(context.Context, *app.PlatformServices) error {
	return nil
}

func executeLocalGitWorkerCommand(ctx context.Context, command string, _ []string, s *app.PlatformServices) (int, bool) {
	if command != "local-git-worker" {
		instrument.Log(ctx, observability.LogLevelError, "unknown worker command", observability.String("command", command))
		return chassis.ExitUsage, true
	}
	if err := app.RunLocalGitWorkers(ctx, s); err != nil {
		instrument.Log(ctx, observability.LogLevelError, "local-git-worker failed", observability.String("error", err.Error()))
		return chassis.ExitDependency, true
	}
	return chassis.ExitSuccess, true
}
