/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI & SUPERVISOR TESTS

 1. Role:
    - Verifies forward targets for Grafana, ArgoCD, Developer Portal, and Platform API.
    - Validates bounded telemetry pipeline non-blocking drops, backoff jitter bounds,
      TunnelPort probe monitoring cancellation, CLISettings loading, and OB v4.0
      W3C traceparent HTTP propagation + code location attributes.
*/
package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
)

type fakeTunnelPort struct {
	probeResult bool
}

func (f fakeTunnelPort) RunTunnel(ctx context.Context, _ forwardTarget, _ io.Writer) error {
	<-ctx.Done()
	return nil
}

func (f fakeTunnelPort) ProbeEndpoint(_ context.Context, _ string) bool {
	return f.probeResult
}

func TestClusterForwardTargetsIncludeUIAndAPI(t *testing.T) {
	required := map[string]string{
		"platform-api":     "8080",
		"developer-portal": "7007",
		"grafana":          "3000",
		"argocd":           "8085",
	}
	found := make(map[string]string, len(clusterForwardTargets))
	for _, target := range clusterForwardTargets {
		found[target.Name] = target.LocalPort
	}
	for name, wantPort := range required {
		if got := found[name]; got != wantPort {
			t.Fatalf("expected target %q on local port %s, got %q", name, wantPort, got)
		}
		if name != "developer-portal" && !isCriticalForwardTarget(name) {
			t.Fatalf("expected %q to be treated as critical forward target", name)
		}
	}
}

func TestLoadCLISettingsReadsKillSwitchAndTiming(t *testing.T) {
	t.Setenv("IDP_PORT_FORWARD_ENABLED", "false")
	t.Setenv("IDP_PF_BIND_TIMEOUT", "5s")
	t.Setenv("IDP_PF_MISSED_THRESHOLD", "4")
	s := config.LoadCLISettings()
	if s.PortForwardEnabled {
		t.Fatal("expected kill switch IDP_PORT_FORWARD_ENABLED=false to disable forwarding")
	}
	if s.BindTimeout != 5*time.Second || s.MissedThreshold != 4 {
		t.Fatalf("unexpected CLI settings: %+v", s)
	}
}

func TestTerminatePIDFileSkipsSelfAndRemovesFile(t *testing.T) {
	dir := t.TempDir()
	pidPath := filepath.Join(dir, supervisorPIDFile)
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatalf("write pid file failed: %v", err)
	}
	terminatePIDFile(pidPath, 50*time.Millisecond)
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("expected pid file to be removed, err=%v", err)
	}
}

func TestBoundedTelemetryPipelineNonBlockingAndJSON(t *testing.T) {
	var buf bytes.Buffer
	p := newTunnelTelemetryPipeline(1, &buf)
	p.Enqueue(context.Background(), trackedTunnelEvent{EventName: "tunnel.started", TargetName: "grafana", Namespace: "dev", Outcome: "ok"})
	p.Enqueue(context.Background(), trackedTunnelEvent{EventName: "tunnel.probe_failed", TargetName: "grafana", Namespace: "dev", Outcome: "error"})
	if p.DroppedCount() != 1 {
		t.Fatalf("expected 1 dropped event when queue full, got %d", p.DroppedCount())
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)
	time.Sleep(30 * time.Millisecond)
	cancel()
	p.Wait(200 * time.Millisecond)
	if !strings.Contains(buf.String(), `"target_name":"grafana"`) {
		t.Fatalf("expected canonical JSON log output, got %q", buf.String())
	}
}

func TestComputeJitteredBackoffBounds(t *testing.T) {
	base := 100 * time.Millisecond
	capDelay := 400 * time.Millisecond
	for attempt := 0; attempt < 5; attempt++ {
		d := computeJitteredBackoff(attempt, base, capDelay)
		if d < base/2 || d > capDelay {
			t.Fatalf("backoff out of bounds [50ms, 400ms]: %v", d)
		}
	}
}

func TestMonitorTunnelWithAdapterCancelsOnMissedProbes(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()
	app := &composedSupervisor{
		settings: config.CLISettings{
			ProbeGrace:      20 * time.Millisecond,
			HealthInterval:  15 * time.Millisecond,
			MissedThreshold: 2,
		},
		telemetry: newTunnelTelemetryPipeline(8, io.Discard),
		adapter:   fakeTunnelPort{probeResult: false},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go monitorTunnelWithAdapter(ctx, cancel, app, forwardTarget{Name: "grafana", Namespace: "dev", LocalPort: port})
	select {
	case <-ctx.Done():
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected monitorTunnelWithAdapter to cancel context after consecutive missed probes")
	}
}

func TestCLISpansAndTraceparentPropagation(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevProp := otel.GetTextMapPropagator()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	t.Cleanup(func() {
		_ = tp.Shutdown(context.Background())
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
	})

	var req *http.Request
	err := instrument.Span(context.Background(), "idp-cli.command.deploy", func(ctx context.Context) error {
		var buildErr error
		req, buildErr = buildAuthTokenRequest(ctx, "tenant-trace")
		return buildErr
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tpHeader := req.Header.Get("Traceparent")
	if !strings.HasPrefix(tpHeader, "00-") {
		t.Fatalf("expected W3C traceparent header to be injected, got %q", tpHeader)
	}
	spans := rec.Ended()
	if len(spans) == 0 {
		t.Fatal("expected recorded CLI span")
	}
	hasCodePath := false
	for _, a := range spans[0].Attributes() {
		if a.Key == "code.file.path" && strings.Contains(a.Value.AsString(), "supervisor_test.go") {
			hasCodePath = true
		}
	}
	if !hasCodePath {
		t.Fatalf("expected OB-20 code.file.path attribute on span, got %+v", spans[0].Attributes())
	}
}
