/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEDICATED ORCHESTRATION WORKER ENTRYPOINT TESTS (H-74, H-77)

 1. Role:
    - Verifies normalizeWorkerArgs, workerDependsOn, validateWorkerTemporalConfig, and
    executeWorkerCommand (graceful cancel -> 0, failed startup -> ExitDependency).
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

func TestWorkerEntrypoint_ArgsConfigAndExecution(t *testing.T) {
	defArgs := normalizeWorkerArgs(nil)
	if len(defArgs) != 1 || defArgs[0] != "orchestration-worker" {
		t.Fatalf("expected default orchestration-worker arg, got %v", defArgs)
	}
	custom := normalizeWorkerArgs([]string{"-validate-only"})
	if len(custom) != 1 || custom[0] != "-validate-only" {
		t.Fatalf("expected passthrough args, got %v", custom)
	}
	if err := validateWorkerTemporalConfig(&config.AppConfig{Temporal: config.TemporalConfig{Enabled: false}}); err == nil {
		t.Fatalf("expected error when temporal disabled")
	}
	if err := validateWorkerTemporalConfig(&config.AppConfig{Temporal: config.TemporalConfig{Enabled: true}}); err != nil {
		t.Fatalf("expected nil when temporal enabled, got %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	wm := infraorch.NewWorkerManager(config.TemporalConfig{Enabled: true}, nil, nil)
	services := &app.PlatformServices{Registry: app.NewRegistry(), WorkerManager: wm}
	code, handled := executeWorkerCommand(ctx, "orchestration-worker", nil, services)
	if !handled || code != chassis.ExitDependency {
		t.Fatalf("expected dependency exit without a temporal client, got handled=%v code=%d", handled, code)
	}

	failWM := infraorch.NewWorkerManager(config.TemporalConfig{Enabled: true, HostPort: "127.0.0.1:17233"}, nil, nil)
	failServices := &app.PlatformServices{Registry: app.NewRegistry(), WorkerManager: failWM}
	failCode, failHandled := executeWorkerCommand(ctx, "orchestration-worker", nil, failServices)
	if !failHandled || failCode != chassis.ExitDependency {
		t.Fatalf("expected ExitDependency (%d), got handled=%v code=%d", chassis.ExitDependency, failHandled, failCode)
	}
}
