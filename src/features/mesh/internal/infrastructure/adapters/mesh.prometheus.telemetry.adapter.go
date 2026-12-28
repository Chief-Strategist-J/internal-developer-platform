/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh PROMETHEUS TELEMETRY ADAPTER

  - Instant queries over Istio request counters through the Prometheus HTTP API.
  - An empty URL reports telemetry as not collected; an unreachable server is a 503.
*/
package adapters

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/api"
	promv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/queries"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

var _ ports.MeshTelemetryPort = (*PrometheusTelemetryAdapter)(nil)

type PrometheusTelemetryAdapter struct {
	api      promv1.API
	executor *resilience.ResilienceExecutor
	limits   ports.MeshLimitsPort
}

type PrometheusOptions struct {
	URL              string
	Limits           ports.MeshLimitsPort
	MaxResponseBytes int64
}

type boundedTransport struct {
	next     http.RoundTripper
	maxBytes int64
}

func (t boundedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	instrument.InjectHTTPHeaders(req.Context(), req.Header)
	res, err := t.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= http.StatusMultipleChoices && res.StatusCode < http.StatusBadRequest {
		_ = res.Body.Close()
		return nil, fmt.Errorf("prometheus redirects are not followed")
	}
	res.Body = http.MaxBytesReader(nil, res.Body, t.maxBytes)
	return res, nil
}

func NewPrometheusTelemetryAdapter(opts PrometheusOptions, cfg resilience.ResilienceConfig) (*PrometheusTelemetryAdapter, error) {
	out := &PrometheusTelemetryAdapter{executor: resilience.NewResilienceExecutor(cfg), limits: opts.Limits}
	if opts.URL == "" {
		return out, nil
	}
	transport := boundedTransport{next: api.DefaultRoundTripper, maxBytes: opts.MaxResponseBytes}
	client, err := api.NewClient(api.Config{Address: opts.URL, RoundTripper: transport})
	if err != nil {
		return nil, err
	}
	out.api = promv1.NewAPI(client)
	return out, nil
}

func (a *PrometheusTelemetryAdapter) Availability(ctx context.Context) (bool, string, error) {
	if a.api == nil {
		return false, contracts.ReasonNoPrometheus, nil
	}
	vector, err := a.query(ctx, queries.FlowProbeSeries)
	if err != nil {
		return false, "", err
	}
	if len(vector) == 0 {
		return false, contracts.ReasonNoSeries, nil
	}
	return true, "", nil
}

func (a *PrometheusTelemetryAdapter) Flows(ctx context.Context, filter ports.FlowFilter) ([]ports.Flow, error) {
	vector, err := a.query(ctx, fmt.Sprintf(queries.FlowRateByPeer, matchers(filter), filter.WindowSeconds))
	if err != nil {
		return nil, err
	}
	out := make([]ports.Flow, 0, len(vector))
	for _, sample := range vector {
		out = append(out, ports.Flow{
			SourceNamespace:      string(sample.Metric["source_workload_namespace"]),
			SourceWorkload:       string(sample.Metric["source_workload"]),
			DestinationNamespace: string(sample.Metric["destination_service_namespace"]),
			DestinationService:   string(sample.Metric["destination_service_name"]),
			ResponseCode:         string(sample.Metric["response_code"]),
			RequestsPerSecond:    float64(sample.Value),
		})
	}
	return out, nil
}

func matchers(f ports.FlowFilter) string {
	out := []string{queries.MatchReporterDestination}
	if len(f.SourceWorkloads) > 0 {
		out = []string{queries.MatchReporterSource, fmt.Sprintf(queries.MatchSourceWorkloads, strings.Join(f.SourceWorkloads, "|"))}
	}
	for format, value := range map[string]string{
		queries.MatchDestinationNS: f.DestinationNamespace, queries.MatchDestinationService: f.DestinationService,
		queries.MatchSourceNS: f.SourceNamespace,
	} {
		if value != "" {
			out = append(out, fmt.Sprintf(format, value))
		}
	}
	return strings.Join(out, ",")
}

func (a *PrometheusTelemetryAdapter) query(ctx context.Context, promql string) (model.Vector, error) {
	if a.api == nil {
		return nil, nil
	}
	limits, err := a.limits.Limits(ctx)
	if err != nil {
		return nil, err
	}
	var out model.Vector
	err = instrument.ClientSpan(ctx, contracts.SpanPrometheus, func(ctx context.Context) error {
		return a.executor.Execute(ctx, true, func(opCtx context.Context) error {
			bounded, cancel := context.WithTimeout(opCtx, time.Duration(limits.RequestTimeoutSeconds)*time.Second)
			defer cancel()
			var err error
			out, err = a.instant(bounded, promql)
			return err
		})
	}, attribute.String(contracts.AttrPeerService, contracts.IntegrationPrometheus))
	return out, err
}

func (a *PrometheusTelemetryAdapter) instant(ctx context.Context, promql string) (model.Vector, error) {
	value, _, _, err := a.api.Query(ctx, promql, time.Now())
	vector, ok := value.(model.Vector)
	if err == nil && !ok {
		err = fmt.Errorf("prometheus returned a non-vector result")
	}
	if err != nil {
		return nil, instrument.FromExternal(kernel.NewPortError(kernel.PortErrorUnavailable, "prometheus query failed", err))
	}
	return vector, nil
}
