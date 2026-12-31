/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TELEMETRY CATALOG (V.3 role 04)

 1. Role:
    - The closed list of read routes outside /api/v1/monitoring that are answered by the tenant's saved sources.
 2. Invariants:
    - The upstream path and fixed parameters are declared here; only Params reach the source from the caller.
    - Items is the JSON path of the list in the vendor answer (arrays are flattened); Keys identify one item for the cursor.
    - A route with no Items answers one object. Zero inline comments below this header.
*/
package contracts

import (
	"encoding/json"
	"net/url"
)

const (
	RouteTelemetryLogFields      = "/api/v1/observability/logs/fields"
	RouteTelemetryMetricCatalog  = "/api/v1/observability/metrics/catalog"
	RouteTelemetryMetricLabels   = "/api/v1/observability/metrics/available-labels"
	RouteTelemetryRecordingRules = "/api/v1/observability/metrics/recording-rules"
	RouteTelemetryAlertRules     = "/api/v1/alerts/rules"
	RouteTelemetryTraces         = "/api/v1/observability/traces"
	RouteTelemetryTraceServices  = "/api/v1/observability/traces/services"
	RouteTelemetryNetworkLatency = "/api/v1/observability/network/latency"
	RouteTelemetryNetworkProbes  = "/api/v1/observability/network/probes"
	RouteTelemetryNetworkDNS     = "/api/v1/observability/network/dns"
	RouteTelemetryNetworkErrors  = "/api/v1/observability/network/errors"
	RouteTelemetryDashboard      = "/api/v1/dashboards/{id}"
	RouteTelemetryRetention      = "/api/v1/monitoring/data-retention"
	RouteTelemetryTarget         = "/api/v1/observability/metrics/targets/{targetId}"

	MsgTargetNotFound = "scrape target not found"

	sourceLoki  = "loki"
	sourceTempo = "tempo"
)

type TelemetryRoute struct {
	Route     string
	Operation MonitoringOperation
	Fixed     url.Values
	Items     []string
	Keys      []string
	PageLimit bool
	Pick      []string
}

type TelemetryItem = json.RawMessage

func telemetryRoute(route, source, upstream string, fixed url.Values, items, keys []string, params ...MonitoringParam) TelemetryRoute {
	return TelemetryRoute{
		Route: route, Fixed: fixed, Items: items, Keys: keys,
		Operation: MonitoringOperation{Source: source, Upstream: upstream, Params: params},
	}
}

func optional(names ...string) []MonitoringParam {
	out := make([]MonitoringParam, 0, len(names))
	for _, name := range names {
		out = append(out, MonitoringParam{Name: name})
	}
	return out
}

func instantRoute(route, promQL string) TelemetryRoute {
	return telemetryRoute(route, SourcePrometheus, "/api/v1/query", url.Values{"query": {promQL}},
		[]string{"data", "result"}, []string{"metric"})
}

func rulesRoute(route, kind string) TelemetryRoute {
	return telemetryRoute(route, SourcePrometheus, "/api/v1/rules", url.Values{"type": {kind}},
		[]string{"data", "groups", "rules"}, []string{"name", "query", "labels"})
}

func TelemetryRoutes(latency, probes, dns, failures string) []TelemetryRoute {
	data := []string{"data"}
	traces := telemetryRoute(RouteTelemetryTraces, sourceTempo, "/api/search", nil,
		[]string{"traces"}, []string{"traceID"}, optional("q", "tags", "start", "end", "minDuration", "maxDuration")...)
	traces.PageLimit = true
	retention := telemetryRoute(RouteTelemetryRetention, SourcePrometheus, "/api/v1/status/flags", nil, nil, nil)
	retention.Pick = []string{"storage.tsdb.retention.time", "storage.tsdb.retention.size"}
	return []TelemetryRoute{
		retention,
		telemetryRoute(RouteTelemetryLogFields, sourceLoki, "/loki/api/v1/detected_fields", nil,
			[]string{"fields"}, []string{"label"},
			append([]MonitoringParam{{Name: "query", Required: true}}, optional("start", "end")...)...),
		telemetryRoute(RouteTelemetryMetricCatalog, SourcePrometheus, "/api/v1/label/__name__/values", nil,
			data, nil, optional("start", "end")...),
		telemetryRoute(RouteTelemetryMetricLabels, SourcePrometheus, "/api/v1/labels", nil,
			data, nil, optional("start", "end")...),
		rulesRoute(RouteTelemetryRecordingRules, "record"),
		rulesRoute(RouteTelemetryAlertRules, "alert"),
		traces,
		telemetryRoute(RouteTelemetryTraceServices, sourceTempo, "/api/search/tag/service.name/values", nil,
			[]string{"tagValues"}, nil, optional("start", "end")...),
		instantRoute(RouteTelemetryNetworkLatency, latency),
		instantRoute(RouteTelemetryNetworkProbes, probes),
		instantRoute(RouteTelemetryNetworkDNS, dns),
		instantRoute(RouteTelemetryNetworkErrors, failures),
		telemetryRoute(RouteTelemetryDashboard, SourceGrafana, "/api/dashboards/uid/{id}", nil,
			nil, nil, MonitoringParam{Name: "id", Required: true}),
	}
}
