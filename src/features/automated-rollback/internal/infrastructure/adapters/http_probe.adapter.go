/*
ALGORITHM & ARCHITECTURE BLUEPRINT: HTTP SYNTHETIC PROBE ADAPTER (V.3 role 11, RB-03, OB v4.0)

1. Purpose:
   - Implements ports.ProbePort by issuing a configured number of GET probes against the configured target,
     spaced by the configured interval, and counting 2xx responses.
2. Invariants:
   - URL, count, interval and per-probe timeout come from config; redirects are blocked.
   - Zero inline comments below this header.
*/

package adapters

import (
	"context"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
)

type ProbeSettings struct {
	URL      string
	Count    int
	Interval time.Duration
	Timeout  time.Duration
}

type HTTPProbeAdapter struct {
	settings ProbeSettings
	client   *http.Client
	executor *resilience.ResilienceExecutor
	wait     func(context.Context, time.Duration) error
}

func NewHTTPProbeAdapter(settings ProbeSettings, wait func(context.Context, time.Duration) error) *HTTPProbeAdapter {
	return &HTTPProbeAdapter{
		settings: settings, wait: wait,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: settings.Timeout, BlockRedirects: true}),
		executor: newAdapterExecutor("automated-rollback-probe"),
	}
}

func (a *HTTPProbeAdapter) RunProbes(ctx context.Context, _, _, _ string) (contracts.ProbeResult, error) {
	start := time.Now()
	res, err := instrument.ClientSpanResult(ctx, "GET synthetic_probe run", func(cctx context.Context) (contracts.ProbeResult, error) {
		res := contracts.ProbeResult{}
		for i := 0; i < a.settings.Count; i++ {
			if i > 0 {
				if wErr := a.wait(cctx, a.settings.Interval); wErr != nil {
					return res, wErr
				}
			}
			res.Total++
			if a.probeOnce(cctx) {
				res.Succeeded++
			}
		}
		return res, nil
	})
	return res, recordCPMetric("automated-rollback-synthetic-probe", "run_probes", start, err)
}

func (a *HTTPProbeAdapter) probeOnce(ctx context.Context) bool {
	if err := validateOutboundURL(a.settings.URL); err != nil {
		instrument.AddEvent(ctx, contracts.EventErrorRecovered, attribute.String(contracts.AttrRecoveryKind, probeFailedKind))
		return false
	}
	var ok bool
	err := a.executor.Execute(ctx, true, func(execCtx context.Context) error {
		req, err := http.NewRequestWithContext(execCtx, http.MethodGet, a.settings.URL, nil)
		if err != nil {
			return instrument.FromExternal(err)
		}
		instrument.InjectHTTPHeaders(execCtx, req.Header)
		resp, doErr := a.client.Do(req)
		if doErr != nil {
			return instrument.FromExternal(doErr)
		}
		defer func() { _ = resp.Body.Close() }()
		ok = resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices
		return nil
	})
	if err != nil {
		instrument.AddEvent(ctx, contracts.EventErrorRecovered, attribute.String(contracts.AttrRecoveryKind, probeFailedKind))
	}
	return ok
}

const probeFailedKind = "probe_counted_failed"
