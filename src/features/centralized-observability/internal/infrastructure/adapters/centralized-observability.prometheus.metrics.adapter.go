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
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type PrometheusAdapter struct {
	baseURL string
	vendor  vendorClient
}

func NewPrometheusAdapter(baseURL string, client *http.Client, opts VendorOptions) *PrometheusAdapter {
	return &PrometheusAdapter{baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), vendor: newVendorClient(vendorPrometheus, client, opts)}
}

func (a *PrometheusAdapter) getJSON(ctx context.Context, tenantID, path string, q url.Values, dst any) error {
	raw, err := a.vendor.get(ctx, tenantID, strings.TrimPrefix(path, "/api/v1/"), a.baseURL, path+"?"+q.Encode())
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return portError(kernel.PortErrorUnknown, "prometheus response is not readable", err)
	}
	return nil
}

func (a *PrometheusAdapter) QueryRange(ctx context.Context, tenantID, promQL string, window contracts.MetricWindow) ([]contracts.MetricPoint, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".adapter.prometheus.query_range", func(ctx context.Context) ([]contracts.MetricPoint, error) {
		q := url.Values{
			"query": {promQL},
			"start": {strconv.FormatInt(window.From.Unix(), 10)},
			"end":   {strconv.FormatInt(window.To.Unix(), 10)},
			"step":  {strconv.Itoa(window.StepSeconds)},
		}
		var body struct {
			Data struct {
				Result []struct {
					Values [][]any `json:"values"`
				} `json:"result"`
			} `json:"data"`
		}
		if err := a.getJSON(ctx, tenantID, "/api/v1/query_range", q, &body); err != nil {
			return nil, err
		}
		return extractPromSeries(body.Data.Result)
	})
}

func extractPromSeries(results []struct {
	Values [][]any `json:"values"`
},
) ([]contracts.MetricPoint, error) {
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
		if err := a.getJSON(ctx, tenantID, "/api/v1/query", q, &body); err != nil {
			return nil, err
		}
		return extractUpByEnv(body.Data.Result), nil
	})
}

func extractUpByEnv(results []struct {
	Metric map[string]string `json:"metric"`
	Value  []any             `json:"value"`
},
) map[string]string {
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
		if err := a.getJSON(ctx, tenantID, "/api/v1/alerts", url.Values{}, &body); err != nil {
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
