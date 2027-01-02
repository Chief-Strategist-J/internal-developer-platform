/*
ALGORITHM & ARCHITECTURE BLUEPRINT: PROMETHEUS PROMQL HTTP ADAPTER (I-42, I-145, I-146, I-147)

 1. Role:
    - Queries Prometheus /api/v1/query for rolling window total requests, consumed errors,
    and multi-window burn rates (1h/5m, 6h/30m, slow long/short).
 2. Invariants:
    - Uses resilience.NewHTTPClient (BlockRedirects: true), resilience.ResilienceExecutor,
    4 MiB io.LimitReader, instrument.ClientSpanResult, and instrument.InjectHTTPHeaders.
    - An address the tenant saved in the portal replaces BaseURL, through the guarded client, with its own breaker.
    - Fails closed on HTTP errors, status="error", NaN, Inf, or empty vector (never returns 0% error rate).
    - Zero comments below package declaration; <= 30 non-blank lines and <= 5 params per function.
*/
package adapters

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/slo-management/internal/contracts"
	"internal-developer-platform/src/features/slo-management/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

const maxPromResponseBytes int64 = 4 << 20

type PromQLConfig struct {
	BaseURL        string
	BearerToken    string
	RequestTimeout time.Duration
	AllowedHosts   []string
	Resilience     resilience.ResilienceConfig
	Tenant  func(ctx context.Context, tenantID string) (string, error)
	Guarded *http.Client
}

type HTTPPrometheusQueryAdapter struct {
	baseURL  string
	token    string
	client   *http.Client
	executor *resilience.ResilienceExecutor

	tenant          func(ctx context.Context, tenantID string) (string, error)
	guarded         *http.Client
	resilience      resilience.ResilienceConfig
	tenantExecutors sync.Map
}

var _ ports.PrometheusQueryPort = (*HTTPPrometheusQueryAdapter)(nil)

func NewHTTPPrometheusQueryAdapter(cfg PromQLConfig) (*HTTPPrometheusQueryAdapter, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.Parse(trimmed)
	tenantOnly := trimmed == "" && cfg.Tenant != nil && cfg.Guarded != nil
	if !tenantOnly && (err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || !isAllowedAdapterHost(parsed.Hostname(), cfg.AllowedHosts)) {
		return nil, instrument.NewError("ConfigError", "valid prometheus BaseURL is required")
	}
	if cfg.RequestTimeout <= 0 {
		return nil, instrument.NewError("ConfigError", "prometheus RequestTimeout must be positive")
	}
	if err := validateAdapterResilience(cfg.Resilience); err != nil {
		return nil, err
	}
	resCfg := cfg.Resilience
	if resCfg.IntegrationID == "" {
		resCfg.IntegrationID = "slo-management-promql"
	}
	if resCfg.KillSwitchKey == "" {
		resCfg.KillSwitchKey = "slo-management-promql"
	}
	return &HTTPPrometheusQueryAdapter{
		baseURL:  trimmed,
		token:    cfg.BearerToken,
		client:   resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: cfg.RequestTimeout, BlockRedirects: true}),
		executor: resilience.NewResilienceExecutor(resCfg),
		tenant:   cfg.Tenant, guarded: cfg.Guarded, resilience: resCfg,
	}, nil
}

func isAllowedAdapterHost(host string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(a), host) {
			return true
		}
	}
	return false
}

func validateAdapterResilience(cfg resilience.ResilienceConfig) error {
	if cfg.MaxConcurrentRequests <= 0 || cfg.FailureThreshold <= 0 || cfg.RecoveryTimeout <= 0 || cfg.HalfOpenMaxRequests <= 0 {
		return instrument.NewError("ConfigError", "adapter ResilienceConfig concurrency, threshold, recovery timeout, and half-open limits must be positive")
	}
	return nil
}

type promInstantResponse struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Error     string `json:"error"`
	Data      struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Value []json.RawMessage `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (a *HTTPPrometheusQueryAdapter) QuerySLIMetrics(ctx context.Context, in ports.PromQLSampleInput) (contracts.SLIMetricSample, error) {
	return instrument.ClientSpanResult(ctx, "promql.slo_management.query_sli", func(c context.Context) (contracts.SLIMetricSample, error) {
		a, err := a.forTenant(c, in.TenantID)
		if err != nil {
			return contracts.SLIMetricSample{}, err
		}
		totalReqs, err := a.evalScalarCount(c, in.SLO.TotalEventsQuery)
		if err != nil {
			return contracts.SLIMetricSample{}, err
		}
		goodReqs, err := a.evalScalarCount(c, in.SLO.GoodEventsQuery)
		if err != nil {
			return contracts.SLIMetricSample{}, err
		}
		return a.buildSampleFromCounts(c, in, totalReqs, goodReqs)
	}, attribute.String("tenant.id", in.TenantID), attribute.String("slo.id", in.SLO.ID))
}

func (a *HTTPPrometheusQueryAdapter) forTenant(ctx context.Context, tenantID string) (*HTTPPrometheusQueryAdapter, error) {
	own := ""
	if a.tenant != nil && a.guarded != nil {
		saved, err := a.tenant(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		own = strings.TrimRight(strings.TrimSpace(saved), "/")
	}
	if own == "" {
		if a.baseURL == "" {
			_, err := NewFailClosedPrometheusAdapter().QuerySLIMetrics(ctx, ports.PromQLSampleInput{})
			return nil, err
		}
		return a, nil
	}
	executor, ok := a.tenantExecutors.Load(own)
	if !ok {
		executor, _ = a.tenantExecutors.LoadOrStore(own, resilience.NewResilienceExecutor(a.resilience))
	}
	return &HTTPPrometheusQueryAdapter{baseURL: own, client: a.guarded, executor: executor.(*resilience.ResilienceExecutor)}, nil
}

func (a *HTTPPrometheusQueryAdapter) buildSampleFromCounts(
	ctx context.Context,
	in ports.PromQLSampleInput,
	totalReqs int64,
	goodReqs int64,
) (contracts.SLIMetricSample, error) {
	consumed := totalReqs - goodReqs
	if consumed < 0 {
		consumed = 0
	}
	b1h, err := a.evalBurnMilli(ctx, in.SLO, in.Config.Critical.LongWindowSeconds)
	if err != nil {
		return contracts.SLIMetricSample{}, err
	}
	b5m, err := a.evalBurnMilli(ctx, in.SLO, in.Config.Critical.ShortWindowSeconds)
	if err != nil {
		return contracts.SLIMetricSample{}, err
	}
	b6h, b30m, bSlowL, bSlowS, err := a.evalRemainingBurnWindows(ctx, in)
	if err != nil {
		return contracts.SLIMetricSample{}, err
	}
	return contracts.SLIMetricSample{
		TotalRequests: totalReqs, ConsumedErrors: consumed,
		Long1hBurnMilli: b1h, Short5mBurnMilli: b5m,
		Long6hBurnMilli: b6h, Short30mBurnMilli: b30m,
		SlowLongBurnMilli: bSlowL, SlowShortBurnMilli: bSlowS,
		EvaluatedAt: in.Now,
	}, nil
}

func (a *HTTPPrometheusQueryAdapter) evalRemainingBurnWindows(ctx context.Context, in ports.PromQLSampleInput) (int64, int64, int64, int64, error) {
	b6h, err := a.evalBurnMilli(ctx, in.SLO, in.Config.Severe.LongWindowSeconds)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	b30m, err := a.evalBurnMilli(ctx, in.SLO, in.Config.Severe.ShortWindowSeconds)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	bSlowL, err := a.evalBurnMilli(ctx, in.SLO, in.Config.Slow.LongWindowSeconds)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	bSlowS, err := a.evalBurnMilli(ctx, in.SLO, in.Config.Slow.ShortWindowSeconds)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	return b6h, b30m, bSlowL, bSlowS, nil
}

func (a *HTTPPrometheusQueryAdapter) evalBurnMilli(ctx context.Context, slo contracts.SLODefinition, windowSec int) (int64, error) {
	allowableRate := float64(contracts.PpmScale-slo.TargetPpm) / float64(contracts.PpmScale)
	query := fmt.Sprintf("((1 - (sum(rate((%s)[%ds])) / clamp_min(sum(rate((%s)[%ds])), 1e-9))) / %g) * 1000", slo.GoodEventsQuery, windowSec, slo.TotalEventsQuery, windowSec, allowableRate)
	val, err := a.queryInstantFloat(ctx, query)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(val)), nil
}

func (a *HTTPPrometheusQueryAdapter) evalScalarCount(ctx context.Context, query string) (int64, error) {
	val, err := a.queryInstantFloat(ctx, query)
	if err != nil {
		return 0, err
	}
	if val < 0 {
		return 0, instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: "prometheus returned negative request count"})
	}
	return int64(math.Round(val)), nil
}

func (a *HTTPPrometheusQueryAdapter) queryInstantFloat(ctx context.Context, promql string) (float64, error) {
	var parsedVal float64
	err := a.executor.Execute(ctx, true, func(execCtx context.Context) error {
		v, qErr := a.doInstantHTTP(execCtx, promql)
		parsedVal = v
		return qErr
	})
	if err != nil {
		return 0, mapPromAppToPortError(err)
	}
	return parsedVal, nil
}

func (a *HTTPPrometheusQueryAdapter) doInstantHTTP(ctx context.Context, promql string) (float64, error) {
	u := a.baseURL + "/api/v1/query?query=" + url.QueryEscape(promql)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, instrument.FromExternal(stderrors.Join(sharedErrors.NewValidationError("invalid promql request"), err))
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, instrument.FromExternal(stderrors.Join(sharedErrors.NewDownstreamUnavailableError("prometheus request failed"), err))
	}
	defer resp.Body.Close()
	return decodePromResponse(resp)
}

func decodePromResponse(resp *http.Response) (float64, error) {
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return 0, instrument.FromExternal(sharedErrors.NewForbiddenError(fmt.Sprintf("prometheus auth failure HTTP %d", resp.StatusCode)))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			return 0, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError(fmt.Sprintf("prometheus HTTP %d", resp.StatusCode)))
		}
		return 0, instrument.FromExternal(sharedErrors.NewValidationError(fmt.Sprintf("prometheus HTTP %d", resp.StatusCode)))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPromResponseBytes))
	if err != nil {
		return 0, instrument.FromExternal(stderrors.Join(sharedErrors.NewDownstreamUnavailableError("read prometheus response failed"), err))
	}
	return parsePromFloatPayload(raw)
}

func parsePromFloatPayload(raw []byte) (float64, error) {
	var body promInstantResponse
	if err := json.Unmarshal(raw, &body); err != nil {
		return 0, instrument.FromExternal(stderrors.Join(sharedErrors.NewDownstreamUnavailableError("decode prometheus payload failed"), err))
	}
	if body.Status != "success" || len(body.Data.Result) == 0 || len(body.Data.Result[0].Value) < 2 {
		return 0, instrument.FromExternal(sharedErrors.NewDownstreamUnavailableError("prometheus returned error or empty vector: " + body.Error))
	}
	var strVal string
	if err := json.Unmarshal(body.Data.Result[0].Value[1], &strVal); err != nil {
		return 0, instrument.FromExternal(stderrors.Join(sharedErrors.NewValidationError("invalid prometheus sample value"), err))
	}
	val, err := strconv.ParseFloat(strVal, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, instrument.FromExternal(stderrors.Join(sharedErrors.NewValidationError("prometheus sample is NaN or Inf"), err))
	}
	return val, nil
}

func mapPromAppToPortError(err error) error {
	var appErr *sharedErrors.ApplicationError
	if !stderrors.As(err, &appErr) {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: err.Error(), Cause: err, Retryable: true})
	}
	if appErr.StatusCode == http.StatusBadRequest || appErr.StatusCode == http.StatusForbidden || appErr.StatusCode == http.StatusUnauthorized {
		return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorRejected, Message: appErr.Message, Cause: err})
	}
	return instrument.FromExternal(&kernel.PortError{Kind: kernel.PortErrorUnavailable, Message: appErr.Message, Cause: err, Retryable: true})
}
