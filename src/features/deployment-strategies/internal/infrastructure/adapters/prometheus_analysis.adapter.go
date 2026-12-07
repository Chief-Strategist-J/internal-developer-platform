/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROMETHEUS ANALYSIS ADAPTER (V.3 role 11, Invariant A, P0-04, Case 03)

 1. Purpose:
    - Real HTTP PromQL query_range client querying Prometheus telemetry for canary analysis gates.
    - Implements ports.AnalysisPort without mock fallbacks.
 2. Invariants:
    - Rejects cross-host redirects and strips auth on redirect (I-146).
    - Caps response body at 4 MiB (I-147); parses HTTP 200 status=error payloads (I-145).
    - Maps 401/403 (credential_failure), 429 (throttled), 4xx (rejected), 5xx/net (unavailable) per I-42.
    - Client-side token bucket rate limit (I-13), ResilienceExecutor (I-04, I-14), kill switch (I-15), OTel + I-120 metrics.
    - Zero inline comments below header.
*/

package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/time/rate"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	promIntegrationID   = "deployment-strategies-prometheus-analysis"
	promMaxRespBytes    = 4 << 20
	promDefaultTimeout  = 5 * time.Second
	promDefaultRPS      = 20
	promDefaultBurst    = 20
)

type PrometheusAdapterConfig struct {
	BaseURL string
	Timeout time.Duration
	RPS     float64
	Burst   int
}

type prometheusQueryRangeResponse struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Error     string `json:"error"`
	Data      struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Values [][]json.RawMessage `json:"values"`
			Value  []json.RawMessage   `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

type PrometheusAnalysisAdapter struct {
	baseURL    string
	parsedHost string
	httpClient *http.Client
	executor   *resilience.ResilienceExecutor
	limiter    *rate.Limiter
	disabled   atomic.Bool
}

func NewPrometheusAnalysisAdapter(cfg PrometheusAdapterConfig, resCfg resilience.ResilienceConfig) (*PrometheusAnalysisAdapter, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, errors.NewValidationError("invalid prometheus base url")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.NewValidationError("prometheus url scheme must be http or https")
	}
	timeout, rps, burst := normalizePrometheusConfig(cfg)
	return &PrometheusAnalysisAdapter{
		baseURL:    trimmed,
		parsedHost: parsed.Host,
		httpClient: buildPrometheusHTTPClient(parsed.Host, timeout),
		executor:   resilience.NewResilienceExecutor(resCfg),
		limiter:    rate.NewLimiter(rate.Limit(rps), burst),
	}, nil
}

func normalizePrometheusConfig(cfg PrometheusAdapterConfig) (time.Duration, float64, int) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = promDefaultTimeout
	}
	rps := cfg.RPS
	if rps <= 0 {
		rps = promDefaultRPS
	}
	burst := cfg.Burst
	if burst <= 0 {
		burst = promDefaultBurst
	}
	return timeout, rps, burst
}

func buildPrometheusHTTPClient(targetHost string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
			req.Header.Del("X-API-Key")
			if req.URL.Host != targetHost {
				return fmt.Errorf("cross-host redirect blocked from %s to %s", targetHost, req.URL.Host)
			}
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
}

func (a *PrometheusAnalysisAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func (a *PrometheusAnalysisAdapter) QueryMetricSamples(ctx context.Context, tenantID, workloadID, metricQuery string, window time.Duration) ([]float64, error) {
	startTime := time.Now()
	var samples []float64
	errKind := ""
	err := observability.WithClientSpan(ctx, "deployment_strategies.prometheus.query_metrics", func(spanCtx context.Context) error {
		queryURL, preErr := a.prepareQueryURL(metricQuery, window, &errKind)
		if preErr != nil {
			return preErr
		}
		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			var execErr error
			samples, execErr = a.fetchMetricRange(opCtx, queryURL, &errKind)
			return execErr
		})
	},
		attribute.String("integration.id", promIntegrationID),
		attribute.String("telemetry.system", "prometheus"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.String("metric.query", metricQuery),
		attribute.Int64("window.seconds", int64(window.Seconds())),
	)
	recordPromResult(err, errKind, startTime)
	if err != nil {
		return nil, err
	}
	return samples, nil
}

func (a *PrometheusAnalysisAdapter) prepareQueryURL(metricQuery string, window time.Duration, errKind *string) (string, error) {
	if a.disabled.Load() {
		*errKind = "disabled"
		return "", errors.NewDownstreamUnavailableError("prometheus analysis adapter disabled by kill switch: fail-closed")
	}
	if strings.TrimSpace(metricQuery) == "" {
		*errKind = "rejected"
		return "", errors.NewValidationError("metric query must not be empty")
	}
	if !a.limiter.Allow() {
		*errKind = "throttled"
		return "", errors.NewDownstreamRateLimitedError("prometheus client rate limit exceeded")
	}
	now := time.Now().UTC()
	if window <= 0 {
		window = time.Minute
	}
	u, parseErr := url.Parse(a.baseURL + "/api/v1/query_range")
	if parseErr != nil {
		*errKind = "rejected"
		return "", errors.NewValidationError("failed to construct prometheus query url")
	}
	q := u.Query()
	q.Set("query", metricQuery)
	q.Set("start", strconv.FormatInt(now.Add(-window).Unix(), 10))
	q.Set("end", strconv.FormatInt(now.Unix(), 10))
	q.Set("step", "15s")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (a *PrometheusAnalysisAdapter) fetchMetricRange(ctx context.Context, queryURL string, errKind *string) ([]float64, error) {
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
	if reqErr != nil {
		*errKind = "rejected"
		return nil, errors.NewValidationError(reqErr.Error())
	}
	resp, doErr := a.httpClient.Do(req)
	if doErr != nil {
		*errKind = "unavailable"
		return nil, errors.NewDownstreamUnavailableError("prometheus query failed: " + doErr.Error())
	}
	defer resp.Body.Close()
	if mappedErr, kind := mapPrometheusHTTPStatus(resp.StatusCode); mappedErr != nil {
		*errKind = kind
		return nil, mappedErr
	}
	return decodePrometheusBody(resp.Body, errKind)
}

func decodePrometheusBody(body io.Reader, errKind *string) ([]float64, error) {
	rawBody, readErr := io.ReadAll(io.LimitReader(body, promMaxRespBytes+1))
	if readErr != nil {
		*errKind = "unavailable"
		return nil, errors.NewDownstreamUnavailableError("failed reading prometheus response: " + readErr.Error())
	}
	if len(rawBody) > promMaxRespBytes {
		*errKind = "rejected"
		return nil, errors.NewValidationError("prometheus response exceeded 4 MiB limit")
	}
	var parsed prometheusQueryRangeResponse
	if unmarshalErr := json.Unmarshal(rawBody, &parsed); unmarshalErr != nil {
		*errKind = "unavailable"
		return nil, errors.NewDownstreamUnavailableError("failed decoding prometheus response: " + unmarshalErr.Error())
	}
	if parsed.Status != "success" {
		*errKind = "rejected"
		return nil, errors.NewValidationError(fmt.Sprintf("prometheus query error (%s): %s", parsed.ErrorType, parsed.Error))
	}
	return extractPrometheusSamples(parsed), nil
}

func recordPromResult(err error, errKind string, start time.Time) {
	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(promIntegrationID, "query_metric_samples", "error", errKind, time.Since(start))
		return
	}
	observability.RecordIntegrationCall(promIntegrationID, "query_metric_samples", "success", "", time.Since(start))
}

func mapPrometheusHTTPStatus(statusCode int) (error, string) {
	switch {
	case statusCode >= 200 && statusCode < 300:
		return nil, ""
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return errors.NewUnauthorizedError(fmt.Sprintf("prometheus credential failure (%d)", statusCode)), "credential_failure"
	case statusCode == http.StatusTooManyRequests:
		return errors.NewDownstreamRateLimitedError("prometheus rate limited request (429)"), "throttled"
	case statusCode >= 400 && statusCode < 500:
		return errors.NewValidationError(fmt.Sprintf("prometheus rejected query (%d)", statusCode)), "rejected"
	default:
		return errors.NewDownstreamUnavailableError(fmt.Sprintf("prometheus server error (%d)", statusCode)), "unavailable"
	}
}

func extractPrometheusSamples(parsed prometheusQueryRangeResponse) []float64 {
	var out []float64
	for _, series := range parsed.Data.Result {
		for _, pair := range series.Values {
			if v, ok := parsePromRawPair(pair); ok {
				out = append(out, v)
			}
		}
		if v, ok := parsePromRawPair(series.Value); ok {
			out = append(out, v)
		}
	}
	return out
}

func parsePromRawPair(pair []json.RawMessage) (float64, bool) {
	if len(pair) < 2 {
		return 0, false
	}
	var valStr string
	if err := json.Unmarshal(pair[1], &valStr); err != nil {
		return 0, false
	}
	v, parseErr := strconv.ParseFloat(valStr, 64)
	return v, parseErr == nil
}
