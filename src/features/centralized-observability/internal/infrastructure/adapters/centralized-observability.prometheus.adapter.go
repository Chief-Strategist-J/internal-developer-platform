/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY PROMETHEUS ADAPTER (I-04, I-14, I-147)

 1. Role:
    - Queries Prometheus HTTP API (/api/v1/query_range, /api/v1/query, /api/v1/alerts)
    using the injected per-store *http.Client with bounded reads.
 2. Invariants:
    - Every function <= 28 lines; <= 5 parameters; zero inline comments below header.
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
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type PrometheusAdapter struct {
	baseURL  string
	client   *http.Client
	maxBytes int64
}

func NewPrometheusAdapter(baseURL string, client *http.Client, opts VendorOptions) *PrometheusAdapter {
	return &PrometheusAdapter{baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), client: client, maxBytes: opts.MaxBytes}
}

func (a *PrometheusAdapter) getJSON(ctx context.Context, path string, q url.Values, dst any) error {
	return instrument.ClientSpan(ctx, "GET prometheus "+strings.TrimPrefix(path, "/api/v1/"), func(ctx context.Context) error {
		return a.attempt(ctx, path, q, dst)
	}, attribute.Int("attempt.number", 1))
}

func (a *PrometheusAdapter) attempt(ctx context.Context, path string, q url.Values, dst any) error {
	if a.baseURL == "" || a.client == nil {
		return portError(kernel.PortErrorUnavailable, "prometheus url or client not configured", nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return portError(kernel.PortErrorInvalid, "prometheus request is not valid", err)
	}
	instrument.InjectHTTPHeaders(ctx, req.Header)
	resp, err := a.client.Do(req)
	if err != nil {
		return portError(kernel.PortErrorUnavailable, "prometheus request failed", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, max(a.maxBytes, 1048576)))
	if err != nil || resp.StatusCode >= 400 {
		return portError(kernel.PortErrorUnavailable, "prometheus query failed", err)
	}
	return instrument.FromExternal(json.Unmarshal(raw, dst))
}

func (a *PrometheusAdapter) QueryRange(ctx context.Context, promQL string, from, to time.Time, step int) ([]contracts.MetricPoint, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".adapter.prometheus.query_range", func(ctx context.Context) ([]contracts.MetricPoint, error) {
		q := url.Values{
			"query": {promQL},
			"start": {strconv.FormatInt(from.Unix(), 10)},
			"end":   {strconv.FormatInt(to.Unix(), 10)},
			"step":  {strconv.Itoa(step)},
		}
		var body struct {
			Data struct {
				Result []struct {
					Values [][]any `json:"values"`
				} `json:"result"`
			} `json:"data"`
		}
		if err := a.getJSON(ctx, "/api/v1/query_range", q, &body); err != nil {
			return nil, err
		}
		return extractPromSeries(body.Data.Result)
	})
}

func extractPromSeries(results []struct {
	Values [][]any `json:"values"`
}) ([]contracts.MetricPoint, error) {
	out := []contracts.MetricPoint{}
	if len(results) == 0 {
		return out, nil
	}
	for _, pair := range results[0].Values {
		if len(pair) < 2 {
			continue
		}
		ts, tsOK := pair[0].(float64)
		valStr, valOK := pair[1].(string)
		val, err := strconv.ParseFloat(valStr, 64)
		if !tsOK || !valOK || err != nil {
			return nil, portError(kernel.PortErrorUnknown, "prometheus sample is not readable", err)
		}
		out = append(out, contracts.MetricPoint{Timestamp: time.Unix(int64(ts), 0).UTC(), Value: val})
	}
	return out, nil
}

func (a *PrometheusAdapter) QueryInstantUp(ctx context.Context, tenantID, appID string) (map[string]string, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".adapter.prometheus.query_up", func(ctx context.Context) (map[string]string, error) {
		q := url.Values{"query": {fmt.Sprintf(`up{tenant_id=%q,app_id=%q}`, tenantID, appID)}}
		var body struct {
			Data struct {
				Result []struct {
					Metric map[string]string `json:"metric"`
					Value  []any             `json:"value"`
				} `json:"result"`
			} `json:"data"`
		}
		if err := a.getJSON(ctx, "/api/v1/query", q, &body); err != nil {
			return nil, err
		}
		return extractUpByEnv(body.Data.Result), nil
	})
}

func extractUpByEnv(results []struct {
	Metric map[string]string `json:"metric"`
	Value  []any             `json:"value"`
}) map[string]string {
	out := map[string]string{}
	for _, r := range results {
		env := r.Metric["environment"]
		if env == "" {
			env = "default"
		}
		valStr := ""
		if len(r.Value) >= 2 {
			valStr, _ = r.Value[1].(string)
		}
		if valStr == "1" {
			out[env] = "HEALTHY"
		} else {
			out[env] = "UNHEALTHY"
		}
	}
	return out
}

type promAlertItem struct {
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	State       string            `json:"state"`
	ActiveAt    time.Time         `json:"activeAt"`
}

func (a *PrometheusAdapter) ListAppAlerts(ctx context.Context, tenantID, appID, status string) ([]contracts.AppAlert, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".adapter.prometheus.alerts", func(ctx context.Context) ([]contracts.AppAlert, error) {
		var body struct {
			Data struct {
				Alerts []promAlertItem `json:"alerts"`
			} `json:"data"`
		}
		if err := a.getJSON(ctx, "/api/v1/alerts", url.Values{}, &body); err != nil {
			return nil, err
		}
		return filterPromAlerts(tenantID, appID, status, body.Data.Alerts), nil
	})
}

func filterPromAlerts(tenantID, appID, status string, raw []promAlertItem) []contracts.AppAlert {
	out := []contracts.AppAlert{}
	for i, al := range raw {
		if al.Labels["tenant_id"] != tenantID || al.Labels["app_id"] != appID {
			continue
		}
		mapped := mapAlertState(al.State)
		if status != "" && mapped != status {
			continue
		}
		out = append(out, buildPromAppAlert(tenantID, appID, i, mapped, al))
	}
	return out
}

func buildPromAppAlert(tenantID, appID string, idx int, mapped string, al promAlertItem) contracts.AppAlert {
	return contracts.AppAlert{
		TenantID: tenantID, ID: fmt.Sprintf("alrt_%s_%d", appID, idx), AppID: appID,
		Environment: al.Labels["environment"], Name: al.Labels["alertname"],
		Severity: mapAlertSeverity(al.Labels["severity"]), Status: mapped,
		Summary: rulesSanitize(al.Annotations["summary"]), FiredAt: al.ActiveAt.UTC(),
	}
}

func rulesSanitize(s string) string {
	if len(s) > 1000 {
		return s[:1000]
	}
	return s
}

func mapAlertState(st string) string {
	if strings.EqualFold(st, "firing") {
		return "FIRING"
	}
	if strings.EqualFold(st, "silenced") {
		return "SILENCED"
	}
	return "RESOLVED"
}

func mapAlertSeverity(sev string) string {
	switch strings.ToUpper(sev) {
	case "CRITICAL":
		return "CRITICAL"
	case "WARNING":
		return "WARNING"
	default:
		return "INFO"
	}
}
