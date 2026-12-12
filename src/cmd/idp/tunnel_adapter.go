/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP TUNNEL PORT, ADAPTER & BOUNDED TELEMETRY PIPELINE

 1. Role:
    - Isolates the kubectl port-forward boundary behind TunnelPort (I-03).
    - Uses src/infra/observability/instrument exclusively for spans, code location,
    error-at-origin capture, and bounded-cardinality integration telemetry (OB-03, OB-20).
    - Enforces backoff with crypto/rand jitter, retry budget, and kill switch (I-14, I-15).
 2. Invariants:
    - Zero direct tracing SDK imports; all spans originate from instrument.*.
    - Zero raw goroutines (OB-50) and zero direct env lookups (CFG-01).
    - Zero mid-function inline comments below this header.
*/
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
)

const integrationRegistryID = "idp-cli-kubectl-port-forward"

type TunnelPort interface {
	RunTunnel(ctx context.Context, target forwardTarget, logWriter io.Writer) error
	ProbeEndpoint(ctx context.Context, localPort string) bool
}

type trackedTunnelEvent struct {
	EventName  string
	TargetName string
	Namespace  string
	Outcome    string
	ErrorKind  string
	TraceID    string
	SpanID     string
	Duration   time.Duration
}

type tunnelTelemetryPipeline struct {
	events  chan trackedTunnelEvent
	logger  *observability.Logger
	dropped atomic.Int64
	done    chan struct{}
}

func newTunnelTelemetryPipeline(queueSize int, logWriter io.Writer) *tunnelTelemetryPipeline {
	if queueSize <= 0 {
		queueSize = 64
	}
	return &tunnelTelemetryPipeline{
		events: make(chan trackedTunnelEvent, queueSize),
		logger: observability.NewLogger(logWriter, "idp-port-forward-supervisor"),
		done:   make(chan struct{}),
	}
}

func (p *tunnelTelemetryPipeline) Start(ctx context.Context) {
	instrument.Launch(ctx, func(runCtx context.Context) {
		defer close(p.done)
		p.drainLoop(runCtx)
	})
}

func (p *tunnelTelemetryPipeline) drainLoop(ctx context.Context) {
	for {
		select {
		case ev := <-p.events:
			p.exportEvent(ctx, ev)
		case <-ctx.Done():
			p.flushRemaining(context.Background())
			return
		}
	}
}

func (p *tunnelTelemetryPipeline) flushRemaining(ctx context.Context) {
	for {
		select {
		case ev := <-p.events:
			p.exportEvent(ctx, ev)
		default:
			return
		}
	}
}

func (p *tunnelTelemetryPipeline) Wait(timeout time.Duration) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-p.done:
	case <-timer.C:
	}
}

func (p *tunnelTelemetryPipeline) Enqueue(ctx context.Context, ev trackedTunnelEvent) {
	ev.TraceID = instrument.TraceID(ctx)
	ev.SpanID = instrument.SpanID(ctx)
	select {
	case p.events <- ev:
	default:
		p.dropped.Add(1)
		observability.RecordIntegrationCall(integrationRegistryID, "telemetry_enqueue", "dropped", "queue_full", 0)
	}
}

func (p *tunnelTelemetryPipeline) DroppedCount() int64 {
	return p.dropped.Load()
}

func (p *tunnelTelemetryPipeline) exportEvent(ctx context.Context, ev trackedTunnelEvent) {
	fields := []observability.Field{
		observability.String("event_name", ev.EventName),
		observability.String("target_name", ev.TargetName),
		observability.String("namespace", ev.Namespace),
		observability.String("outcome", ev.Outcome),
		observability.String("trace_id", ev.TraceID),
		observability.String("span_id", ev.SpanID),
		observability.Int64("duration_ms", ev.Duration.Milliseconds()),
	}
	if ev.ErrorKind != "" {
		fields = append(fields, observability.String("error_kind", ev.ErrorKind))
		p.logger.Warn(ctx, "tunnel lifecycle event", fields...)
		return
	}
	p.logger.Info(ctx, "tunnel lifecycle event", fields...)
}

type kubectlTunnelAdapter struct {
	settings config.CLISettings
}

func newKubectlTunnelAdapter(settings config.CLISettings) *kubectlTunnelAdapter {
	return &kubectlTunnelAdapter{settings: settings}
}

type tailCaptureWriter struct {
	buf []byte
	max int
}

func (w *tailCaptureWriter) Write(p []byte) (int, error) {
	if w.max <= 0 {
		w.max = 512
	}
	w.buf = append(w.buf, p...)
	if len(w.buf) > w.max {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.max:]...)
	}
	return len(p), nil
}

func (w *tailCaptureWriter) Summary() string {
	return strings.TrimSpace(string(w.buf))
}

func (a *kubectlTunnelAdapter) RunTunnel(ctx context.Context, target forwardTarget, logWriter io.Writer) error {
	if !a.settings.PortForwardEnabled {
		observability.RecordIntegrationCall(integrationRegistryID, "port_forward", "disabled", "kill_switch", 0)
		return nil
	}
	started := time.Now()
	err := instrument.ClientSpan(ctx, "idp-cli.kubectl.port_forward", func(spanCtx context.Context) error {
		return a.execPortForward(spanCtx, target, logWriter, started)
	}, attribute.String("app.feature", "idp-cli"), attribute.String("app.role", "adapter"), attribute.String("integration.id", integrationRegistryID), attribute.String("target.name", target.Name), attribute.String("k8s.namespace", target.Namespace))
	return err
}

func (a *kubectlTunnelAdapter) execPortForward(spanCtx context.Context, target forwardTarget, logWriter io.Writer, started time.Time) error {
	tail := &tailCaptureWriter{max: 512}
	bindAddr := a.settings.PortForwardBindAddr
	if bindAddr == "" {
		bindAddr = "127.0.0.1"
	}
	cmd := exec.CommandContext(spanCtx, "kubectl", "--context", "kind-"+a.settings.ClusterName, "port-forward", target.Resource, "-n", target.Namespace, "--address", bindAddr, target.LocalPort+":"+target.RemotePort)
	cmd.Stdout = logWriter
	cmd.Stderr = io.MultiWriter(logWriter, tail)
	cmd.WaitDelay = a.settings.StopGrace
	if runErr := cmd.Run(); runErr != nil && spanCtx.Err() == nil {
		observability.RecordIntegrationCall(integrationRegistryID, "port_forward", "error", "tunnel_closed", time.Since(started))
		msg := "kubectl port-forward exited"
		if summary := tail.Summary(); summary != "" {
			msg = fmt.Sprintf("%s: %s", msg, summary)
		}
		return instrument.NewError("tunnel_closed", msg, runErr)
	}
	observability.RecordIntegrationCall(integrationRegistryID, "port_forward", "ok", "", time.Since(started))
	return nil
}

func (a *kubectlTunnelAdapter) ProbeEndpoint(ctx context.Context, localPort string) bool {
	started := time.Now()
	err := instrument.ClientSpan(ctx, "idp-cli.tcp.probe", func(probeCtx context.Context) error {
		dialer := net.Dialer{Timeout: a.settings.ProbeTimeout}
		conn, dialErr := dialer.DialContext(probeCtx, "tcp", net.JoinHostPort("127.0.0.1", localPort))
		if dialErr != nil {
			observability.RecordIntegrationCall(integrationRegistryID, "tcp_probe", "error", "dial_failed", time.Since(started))
			return instrument.FromExternal(dialErr)
		}
		_ = conn.Close()
		observability.RecordIntegrationCall(integrationRegistryID, "tcp_probe", "ok", "", time.Since(started))
		return nil
	}, attribute.String("app.feature", "idp-cli"), attribute.String("app.role", "adapter"))
	return err == nil
}

func computeJitteredBackoff(attempt int, base time.Duration, capDelay time.Duration) time.Duration {
	if base <= 0 {
		base = time.Second
	}
	if capDelay < base {
		capDelay = base
	}
	expMs := math.Min(float64(capDelay.Milliseconds()), float64(base.Milliseconds())*math.Pow(2, float64(attempt)))
	halfMs := int64(expMs / 2)
	if halfMs <= 0 {
		return base
	}
	jitter, err := rand.Int(rand.Reader, big.NewInt(halfMs+1))
	if err != nil {
		return time.Duration(halfMs) * time.Millisecond
	}
	return time.Duration(halfMs+jitter.Int64()) * time.Millisecond
}

func buildRetryBudget(settings config.CLISettings) *resilience.RetryBudget {
	ratio := settings.RetryBudgetRatio
	if ratio <= 0 || ratio > 1 {
		ratio = 0.25
	}
	return resilience.NewRetryBudget(ratio, 20.0)
}
