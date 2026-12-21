/*
ALGORITHM & ARCHITECTURE BLUEPRINT: FORENSIC TELEMETRY ADAPTER (V.3 role 11, I-03, I-146, OB v4.0, RB-10)

1. Purpose:
   - Implements ForensicTelemetryPort over HTTP: recent OTel traces of the service from Tempo, and pprof profiles from
     one canary pod (D-RB-QUARANTINE: logs, traces and profiles are captured; a heap dump is a separate artifact that
     the service requests only with a per-incident approval).
2. Invariants:
   - Outbound HTTP uses resilience.NewHTTPClient with redirects blocked; response bodies are size-limited.
   - The pprof target is built only from a validated pod IP and the configured port.
   - Tempo and pprof endpoints and durations arrive from config; this file holds no values.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

const maxForensicBody = 64 << 20

type HTTPForensicTelemetryAdapter struct {
	tempoURL       string
	pprofPort      int
	profileSeconds int
	lookback       time.Duration
	client         *http.Client
	executor       *resilience.ResilienceExecutor
	now            func() time.Time
}

type ForensicTelemetrySettings struct {
	TempoURL       string
	PprofPort      int
	ProfileSeconds int
	Lookback       time.Duration
	Timeout        time.Duration
}

func NewHTTPForensicTelemetryAdapter(s ForensicTelemetrySettings) *HTTPForensicTelemetryAdapter {
	return &HTTPForensicTelemetryAdapter{
		tempoURL: strings.TrimRight(s.TempoURL, "/"), pprofPort: s.PprofPort, profileSeconds: s.ProfileSeconds, lookback: s.Lookback,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: s.Timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-forensic-telemetry"),
		now:      time.Now,
	}
}

func (a *HTTPForensicTelemetryAdapter) CollectTraces(ctx context.Context, serviceName string) ([]byte, error) {
	start := time.Now()
	body, err := instrument.ClientSpanResult(ctx, "GET tempo forensic_traces", func(cctx context.Context) ([]byte, error) {
		target := a.tempoURL + queries.TempoSearchPath + "?" + queries.BuildTempoSearchQuery(serviceName, a.now(), a.lookback)
		return a.get(cctx, target, "tempo trace search")
	})
	return body, recordCPMetric("automated-rollback-forensic-telemetry", "collect_traces", start, err)
}

func (a *HTTPForensicTelemetryAdapter) CollectProfile(ctx context.Context, podIP string, artifact contracts.ForensicArtifact) ([]byte, error) {
	start := time.Now()
	body, err := instrument.ClientSpanResult(ctx, "GET pprof forensic_profile", func(cctx context.Context) ([]byte, error) {
		target, uErr := queries.BuildPprofURL(podIP, a.pprofPort, artifact, a.profileSeconds)
		if uErr != nil {
			return nil, instrument.NewError("validation", "pprof target is not a valid pod address", uErr)
		}
		return a.get(cctx, target, "pprof profile")
	})
	return body, recordCPMetric("automated-rollback-forensic-telemetry", "collect_profile", start, err)
}

func (a *HTTPForensicTelemetryAdapter) get(ctx context.Context, target, what string) ([]byte, error) {
	if uErr := validateOutboundURL(target); uErr != nil {
		return nil, uErr
	}
	var out []byte
	err := a.executor.Execute(ctx, true, func(execCtx context.Context) error {
		b, gErr := a.doGet(execCtx, target, what)
		out = b
		return gErr
	})
	return out, err
}

func (a *HTTPForensicTelemetryAdapter) doGet(ctx context.Context, target, what string) ([]byte, error) {
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if reqErr != nil {
		return nil, instrument.FromExternal(reqErr)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, doErr := a.client.Do(req)
	if doErr != nil {
		return nil, instrument.FromExternal(sharederrors.NewDownstreamUnavailableError(what + " request failed"))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, instrument.NewError("unavailable", what+" returned a non-200 status")
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxForensicBody))
	if readErr != nil {
		return nil, instrument.FromExternal(readErr)
	}
	return body, nil
}
