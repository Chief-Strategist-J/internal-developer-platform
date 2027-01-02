/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP DURABLE PORT-FORWARD SUPERVISOR

 1. Role:
    - Composes and supervises kubectl port-forward tunnels behind TunnelPort and
    tunnelTelemetryPipeline via instrument.* wrappers and CLISettings parameters.
 2. Invariants:
    - Zero direct tracing SDK imports; spans execute via instrument.Span (OB-03).
    - All background goroutines launch via instrument.Launch (OB-50).
    - Zero raw os.Getenv calls and zero mid-function inline comments below this header.
*/
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	supervisorEnvKey      = "IDP_INTERNAL_SUPERVISOR"
	supervisorExcludedKey = "IDP_PF_EXCLUDED_TARGETS"
	supervisorPIDFile     = "supervisor.pid"
	supervisorExclFile    = "supervisor.excl"
	supervisorLogFile     = "supervisor.log"
)

type composedSupervisor struct {
	settings  config.CLISettings
	tpStop    func(context.Context) error
	telemetry *tunnelTelemetryPipeline
	adapter   TunnelPort
	budget    *resilience.RetryBudget
	logFile   *os.File
}

func startPortForwards() error {
	return startPortForwardsWithExclusions(closedForwards(config.LoadCLISettings()))
}

func startPortForwardsWithExclusions(excluded map[string]bool) error {
	settings := config.LoadCLISettings()
	if !settings.PortForwardEnabled {
		return nil
	}
	exclCSV := formatExcludedTargets(excluded)
	if supervisorAlreadyHealthy(settings, excluded, exclCSV) {
		return nil
	}
	stopPortForwards()
	pidsDir, logsDir, err := ensureRunDirectories()
	if err != nil {
		return err
	}
	pid, err := spawnSupervisorProcess(filepath.Join(logsDir, supervisorLogFile), exclCSV)
	if err != nil {
		return err
	}
	pidPath := filepath.Join(pidsDir, supervisorPIDFile)
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		_ = syscall.Kill(-pid, syscall.SIGTERM)
		return err
	}
	_ = os.WriteFile(filepath.Join(pidsDir, supervisorExclFile), []byte(exclCSV), 0o644)
	if verifyErr := verifyBoundForwardTargets(settings, excluded); verifyErr != nil {
		terminatePIDFile(pidPath, settings.StopGrace)
		return verifyErr
	}
	return nil
}

func supervisorAlreadyHealthy(settings config.CLISettings, excluded map[string]bool, exclCSV string) bool {
	pidsDir := filepath.Join(runDir(), "pids")
	raw, err := os.ReadFile(filepath.Join(pidsDir, supervisorPIDFile))
	if err != nil {
		return false
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if convErr != nil || !processAlive(pid) || !processMatchesAllowedNames(pid) {
		return false
	}
	prevExcl, _ := os.ReadFile(filepath.Join(pidsDir, supervisorExclFile))
	if strings.TrimSpace(string(prevExcl)) != exclCSV {
		return false
	}
	for _, target := range clusterForwardTargets {
		if excluded[target.Name] || !isCriticalForwardTarget(target.Name) {
			continue
		}
		if !portOpen(target.LocalPort) {
			return false
		}
	}
	return true
}

func formatExcludedTargets(excluded map[string]bool) string {
	if len(excluded) == 0 {
		return ""
	}
	var names []string
	for name, skip := range excluded {
		if skip {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}

func parseExcludedTargets(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out[trimmed] = true
		}
	}
	return out
}

func ensureRunDirectories() (string, string, error) {
	pidsDir := filepath.Join(runDir(), "pids")
	logsDir := filepath.Join(runDir(), "logs")
	if err := os.MkdirAll(pidsDir, 0o755); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return "", "", err
	}
	return pidsDir, logsDir, nil
}

func spawnSupervisorProcess(logPath string, excludedCSV string) (int, error) {
	exePath, err := os.Executable()
	if err != nil {
		return 0, err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(exePath)
	cmd.Env = append(os.Environ(), supervisorEnvKey+"=1", supervisorExcludedKey+"="+excludedCSV)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return 0, err
	}
	_ = logFile.Close()
	return cmd.Process.Pid, nil
}

func verifyBoundForwardTargets(settings config.CLISettings, excluded map[string]bool) error {
	for _, target := range clusterForwardTargets {
		if excluded[target.Name] {
			continue
		}
		if waitForPortOpen(target.LocalPort, settings.BindTimeout) {
			continue
		}
		if isCriticalForwardTarget(target.Name) {
			return fmt.Errorf("port-forward for %s (%s:%s) failed to listen on 127.0.0.1:%s", target.Name, target.Resource, target.RemotePort, target.LocalPort)
		}
		fmt.Printf("[WARN] port-forward for %s did not bind 127.0.0.1:%s within %s\n", target.Name, target.LocalPort, settings.BindTimeout)
	}
	return nil
}

func isCriticalForwardTarget(name string) bool {
	return name == "postgres" || name == "platform-api" || name == "grafana" || name == "argocd"
}

func runSupervisorDaemon(settings config.CLISettings) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	app, err := composeSupervisor(settings)
	if err != nil {
		return err
	}
	defer shutdownSupervisor(app)
	runLongLivedSupervisor(ctx, app)
	return nil
}

func composeSupervisor(settings config.CLISettings) (*composedSupervisor, error) {
	_, logsDir, err := ensureRunDirectories()
	if err != nil {
		return nil, err
	}
	logFile, err := os.OpenFile(filepath.Join(logsDir, supervisorLogFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	_, tpStop, tpErr := observability.InitTracer("idp-port-forward-supervisor", settings.OTLPEndpoint)
	if tpErr != nil {
		_ = logFile.Close()
		return nil, tpErr
	}
	return &composedSupervisor{
		settings:  settings,
		tpStop:    tpStop,
		telemetry: newTunnelTelemetryPipeline(settings.EventQueueSize, logFile),
		adapter:   newKubectlTunnelAdapter(settings),
		budget:    buildRetryBudget(settings),
		logFile:   logFile,
	}, nil
}

func runLongLivedSupervisor(rootCtx context.Context, app *composedSupervisor) {
	excluded := parseExcludedTargets(app.settings.ExcludedTargets)
	_ = instrument.Span(rootCtx, "idp-cli.lifecycle.supervisor.run", func(ctx context.Context) error {
		app.telemetry.Start(ctx)
		var wg sync.WaitGroup
		for _, target := range clusterForwardTargets {
			if excluded[target.Name] {
				continue
			}
			wg.Add(1)
			t := target
			instrument.Launch(ctx, func(targetCtx context.Context) {
				defer wg.Done()
				superviseTargetLoop(targetCtx, app, t)
			})
		}
		<-ctx.Done()
		wg.Wait()
		return nil
	}, attribute.String("app.feature", "idp-cli"), attribute.String("app.role", "lifecycle"))
}

func shutdownSupervisor(app *composedSupervisor) {
	app.telemetry.Wait(app.settings.StopGrace)
	if app.tpStop != nil {
		drainCtx, cancel := context.WithTimeout(context.Background(), app.settings.StopGrace)
		_ = app.tpStop(drainCtx)
		cancel()
	}
	if app.logFile != nil {
		_ = app.logFile.Close()
	}
}

func superviseTargetLoop(ctx context.Context, app *composedSupervisor, target forwardTarget) {
	logsDir := filepath.Join(runDir(), "logs")
	attempt := 0
	for ctx.Err() == nil {
		app.budget.RecordRequest()
		started := time.Now()
		runSupervisedCycle(ctx, app, target, filepath.Join(logsDir, target.Name+".log"))
		if ctx.Err() != nil {
			app.telemetry.Enqueue(ctx, trackedTunnelEvent{EventName: "tunnel.stopped", TargetName: target.Name, Namespace: target.Namespace, Outcome: "stopped", Duration: time.Since(started)})
			return
		}
		delay := waitReconnectDelay(ctx, app, target, &attempt, time.Since(started))
		if delay == 0 {
			return
		}
	}
}

func runSupervisedCycle(ctx context.Context, app *composedSupervisor, target forwardTarget, logPath string) {
	_ = instrument.Span(ctx, "idp-cli.supervisor.target_cycle", func(cycleSpanCtx context.Context) error {
		if !app.settings.PortForwardEnabled {
			app.telemetry.Enqueue(cycleSpanCtx, trackedTunnelEvent{EventName: "tunnel.disabled", TargetName: target.Name, Namespace: target.Namespace, Outcome: "disabled"})
			return nil
		}
		logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			app.telemetry.Enqueue(cycleSpanCtx, trackedTunnelEvent{EventName: "tunnel.probe_failed", TargetName: target.Name, Namespace: target.Namespace, Outcome: "error", ErrorKind: "log_open"})
			return nil
		}
		defer func() { _ = logFile.Close() }()
		executeCycleWithMonitor(cycleSpanCtx, app, target, logFile)
		return nil
	}, attribute.String("app.feature", "idp-cli"), attribute.String("app.role", "worker"), attribute.String("target.name", target.Name))
}

func executeCycleWithMonitor(ctx context.Context, app *composedSupervisor, target forwardTarget, logFile *os.File) {
	started := time.Now()
	cycleCtx, cancelCycle := context.WithCancel(ctx)
	defer cancelCycle()
	app.telemetry.Enqueue(cycleCtx, trackedTunnelEvent{EventName: "tunnel.started", TargetName: target.Name, Namespace: target.Namespace, Outcome: "ok"})
	instrument.Launch(cycleCtx, func(probeCtx context.Context) {
		monitorTunnelWithAdapter(probeCtx, cancelCycle, app, target)
	})
	if err := app.adapter.RunTunnel(cycleCtx, target, logFile); err != nil && ctx.Err() == nil {
		app.telemetry.Enqueue(cycleCtx, trackedTunnelEvent{EventName: "tunnel.probe_failed", TargetName: target.Name, Namespace: target.Namespace, Outcome: "error", ErrorKind: "tunnel_closed", Duration: time.Since(started)})
	}
}

func monitorTunnelWithAdapter(ctx context.Context, cancel context.CancelFunc, app *composedSupervisor, target forwardTarget) {
	_ = waitForPortOpen(target.LocalPort, app.settings.ProbeGrace)
	ticker := time.NewTicker(app.settings.HealthInterval)
	defer ticker.Stop()
	missed := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if recordProbeResult(ctx, app, target, &missed) {
				cancel()
				return
			}
		}
	}
}

func recordProbeResult(ctx context.Context, app *composedSupervisor, target forwardTarget, missed *int) bool {
	if app.adapter.ProbeEndpoint(ctx, target.LocalPort) {
		*missed = 0
		return false
	}
	*missed++
	app.telemetry.Enqueue(ctx, trackedTunnelEvent{EventName: "tunnel.probe_failed", TargetName: target.Name, Namespace: target.Namespace, Outcome: "error", ErrorKind: "tcp_probe"})
	return *missed >= app.settings.MissedThreshold
}

func waitReconnectDelay(ctx context.Context, app *composedSupervisor, target forwardTarget, attempt *int, uptime time.Duration) time.Duration {
	if uptime > app.settings.RetryMaxDelay {
		*attempt = 0
	}
	delay := computeJitteredBackoff(*attempt, app.settings.RetryBaseDelay, app.settings.RetryMaxDelay)
	if !app.budget.TryAcquireRetryToken() {
		delay = app.settings.RetryMaxDelay
	}
	*attempt++
	app.telemetry.Enqueue(ctx, trackedTunnelEvent{EventName: "tunnel.reconnecting", TargetName: target.Name, Namespace: target.Namespace, Outcome: "reconnecting", Duration: delay})
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 0
	case <-timer.C:
		return delay
	}
}

func stopPortForwards() {
	settings := config.LoadCLISettings()
	pidsDir := filepath.Join(runDir(), "pids")
	terminatePIDFile(filepath.Join(pidsDir, supervisorPIDFile), settings.StopGrace)
	_ = os.Remove(filepath.Join(pidsDir, supervisorExclFile))
}

func terminatePIDFile(pidPath string, stopGrace time.Duration) {
	pidBytes, err := os.ReadFile(pidPath)
	if err == nil {
		if pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidBytes))); convErr == nil && pid > 0 && pid != os.Getpid() {
			if processMatchesAllowedNames(pid) {
				if killErr := syscall.Kill(-pid, syscall.SIGTERM); killErr != nil {
					_ = syscall.Kill(pid, syscall.SIGTERM)
				}
				waitForPIDExit(pid, stopGrace)
			}
		}
	}
	_ = os.Remove(pidPath)
}

func waitForPIDExit(pid int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	if killErr := syscall.Kill(-pid, syscall.SIGKILL); killErr != nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
