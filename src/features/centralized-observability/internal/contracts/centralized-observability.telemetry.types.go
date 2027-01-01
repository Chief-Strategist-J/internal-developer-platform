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

func telemetryRoute(route string, op MonitoringOperation, items, keys []string) TelemetryRoute {
	return TelemetryRoute{Route: route, Items: items, Keys: keys, Operation: op}
}

func upstreamOf(source, upstream string, params ...MonitoringParam) MonitoringOperation {
	return MonitoringOperation{Source: source, Upstream: upstream, Params: params}
}

func optional(names ...string) []MonitoringParam {
	out := make([]MonitoringParam, 0, len(names))
	for _, name := range names {
		out = append(out, MonitoringParam{Name: name})
	}
	return out
}

func instantRoute(route, promQL string) TelemetryRoute {
	out := telemetryRoute(route, upstreamOf(SourcePrometheus, "/api/v1/query"), []string{"data", "result"}, []string{"metric"})
	out.Fixed = url.Values{"query": {promQL}}
	return out
}

func rulesRoute(route, kind string) TelemetryRoute {
	out := telemetryRoute(route, upstreamOf(SourcePrometheus, "/api/v1/rules"), []string{"data", "groups", "rules"}, []string{"name", "query", "labels"})
	out.Fixed = url.Values{"type": {kind}}
	return out
}

func TelemetryRoutes(latency, probes, dns, failures string) []TelemetryRoute {
	data := []string{"data"}
	traces := telemetryRoute(RouteTelemetryTraces, upstreamOf(sourceTempo, "/api/search", optional("q", "tags", "start", "end", "minDuration", "maxDuration")...),
		[]string{"traces"}, []string{"traceID"})
	traces.PageLimit = true
	retention := telemetryRoute(RouteTelemetryRetention, upstreamOf(SourcePrometheus, "/api/v1/status/flags"), nil, nil)
	retention.Pick = []string{"storage.tsdb.retention.time", "storage.tsdb.retention.size"}
	return []TelemetryRoute{
		retention,
		telemetryRoute(RouteTelemetryLogFields, upstreamOf(sourceLoki, "/loki/api/v1/detected_fields",
			append([]MonitoringParam{{Name: "query", Required: true}}, optional("start", "end")...)...),
			[]string{"fields"}, []string{"label"}),
		telemetryRoute(RouteTelemetryMetricCatalog, upstreamOf(SourcePrometheus, "/api/v1/label/__name__/values", optional("start", "end")...), data, nil),
		telemetryRoute(RouteTelemetryMetricLabels, upstreamOf(SourcePrometheus, "/api/v1/labels", optional("start", "end")...), data, nil),
		rulesRoute(RouteTelemetryRecordingRules, "record"),
		rulesRoute(RouteTelemetryAlertRules, "alert"),
		traces,
		telemetryRoute(RouteTelemetryTraceServices, upstreamOf(sourceTempo, "/api/search/tag/service.name/values", optional("start", "end")...),
			[]string{"tagValues"}, nil),
		instantRoute(RouteTelemetryNetworkLatency, latency),
		instantRoute(RouteTelemetryNetworkProbes, probes),
		instantRoute(RouteTelemetryNetworkDNS, dns),
		instantRoute(RouteTelemetryNetworkErrors, failures),
		telemetryRoute(RouteTelemetryDashboard, upstreamOf(SourceGrafana, "/api/dashboards/uid/{id}", MonitoringParam{Name: "id", Required: true}), nil, nil),
	}
}
