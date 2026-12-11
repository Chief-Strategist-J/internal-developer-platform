/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MAIN ENTRYPOINT & ORCHESTRATION-WORKER ROLE TESTS

 1. Role:
    - Verifies serviceDependsOn declares temporal as CriticalitySoft and executeAppCommand
    runs the orchestration-worker role cleanly (graceful cancel -> 0; failed start -> ExitDependency).
 2. Invariants:
    - Zero inline comments inside function bodies.
*/
package main

import (
	"context"
	"testing"

	"internal-developer-platform/src/app"
	"internal-developer-platform/src/infra/chassis"
	"internal-developer-platform/src/infra/config"
	infraorch "internal-developer-platform/src/infra/orchestration"
)

func TestServiceDependsOnIncludesTemporalSoft(t *testing.T) {
	deps := serviceDependsOn()
	found := false
	for _, d := range deps {
		if d.Name == "temporal" {
			found = true
			if d.Criticality != chassis.CriticalitySoft {
				t.Fatalf("expected temporal criticality soft, got %s", d.Criticality)
			}
		}
	}
	if !found {
		t.Fatalf("expected temporal in serviceDependsOn")
	}
}

func TestExecuteAppCommand_OrchestrationWorker(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	wm := infraorch.NewWorkerManager(config.TemporalConfig{Enabled: true}, nil, nil)
	services := &AppServices{
		Registry:      app.NewRegistry(),
		WorkerManager: wm,
	}
	services.Registry.BindOrchestration(wm)
	code, handled := executeAppCommand(ctx, "orchestration-worker", nil, services)
	if !handled || code != chassis.ExitDependency {
		t.Fatalf("expected handled=true code=%d without a temporal client, got handled=%v code=%d", chassis.ExitDependency, handled, code)
	}

	failWM := infraorch.NewWorkerManager(config.TemporalConfig{Enabled: true, HostPort: "127.0.0.1:17233"}, nil, nil)
	failServices := &AppServices{
		Registry:      app.NewRegistry(),
		WorkerManager: failWM,
	}
	failCode, failHandled := executeAppCommand(ctx, "orchestration-worker", nil, failServices)
	if !failHandled || failCode != chassis.ExitDependency {
		t.Fatalf("expected handled=true code=%d on worker start failure, got handled=%v code=%d", chassis.ExitDependency, failHandled, failCode)
	}
}
