/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD OPTIONS TESTS (V.3 role 04)

 1. Role:
    - Verifies the build options read model agrees with the admission switches: reasons when off, local-host target for the host executor, default mode selection.
 2. Invariants:
    - Zero sleeps; zero inline comments below this header.
*/
package tests

import (
	"context"
	"testing"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/service"
)

func buildOptionFor(opts contracts.BuildOptions, mode string) contracts.BuildOption {
	for _, o := range opts.Options {
		if o.Mode == mode {
			return o
		}
	}
	return contracts.BuildOption{}
}

func TestDOBuildOptionsExplainWhyServerAndCIAreOff(t *testing.T) {
	env := newEnv(t)
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, &pbRollout{})
	opts := svc.BuildOptions(context.Background(), env.tenant("a"))
	server, ci := buildOptionFor(opts, contracts.BuildModeServer), buildOptionFor(opts, contracts.BuildModeCI)
	if server.Available || server.Reason != contracts.MsgOptionServerOff || ci.Available || ci.Reason != contracts.MsgOptionCIOff || opts.DefaultMode != "" {
		t.Fatalf("options = %+v", opts)
	}
}

func TestDOBuildOptionsHostExecutorIsLocalHostAndDefault(t *testing.T) {
	env := newEnv(t)
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, &pbRollout{})
	svc.WithBuild(&fakeBuilder{}, nil, nil, pbGate{admit: true}, service.BuildSettings{ServerEnabled: true, ImageRepositoryPrefix: "idp-test", ServerExecutor: contracts.BuildExecutorHost, BatchSize: 1, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour})
	opts := svc.BuildOptions(context.Background(), env.tenant("a"))
	server := buildOptionFor(opts, contracts.BuildModeServer)
	if !server.Available || server.Target != contracts.BuildTargetLocalHost || server.Reason != "" || opts.DefaultMode != contracts.BuildModeServer {
		t.Fatalf("options = %+v", opts)
	}
}

func TestDOBuildOptionsServerOnWithoutBuilderSaysBuilderDidNotStart(t *testing.T) {
	env := newEnv(t)
	svc := service.NewDeploymentOrchestratorService(env.repo, pbGates{}, nil, &pbRollout{})
	svc.WithBuild(nil, nil, nil, nil, service.BuildSettings{ServerEnabled: true, ImageRepositoryPrefix: "idp-test", BatchSize: 1, ClaimLease: time.Hour, StageTimeout: time.Minute, TotalDeadline: time.Hour})
	server := buildOptionFor(svc.BuildOptions(context.Background(), env.tenant("a")), contracts.BuildModeServer)
	if server.Available || server.Reason != contracts.MsgOptionServerNoBuild {
		t.Fatalf("server option = %+v", server)
	}
}
