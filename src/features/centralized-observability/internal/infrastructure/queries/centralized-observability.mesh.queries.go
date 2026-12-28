/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH QUERIES (V.3 role 12)

  - PromQL over Istio standard metrics and TraceQL over Tempo resource attributes; callers never supply query text.
  - Namespace and service names are validated DNS labels; the tenant is always quoted.
*/
package queries

import (
	"fmt"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
)

const (
	byService = "destination_service_namespace, destination_service_name"
	errorCode = `response_code=~"5.."`
	unknownNS = "unknown"

	rateSum     = `sum by (%s) (rate(%s{%s}[%ds]))`
	quantile    = `histogram_quantile(%s, sum by (le, %s) (rate(istio_request_duration_milliseconds_bucket{%s}[%ds])))`
	quantileAll = `histogram_quantile(%s, sum by (le) (rate(istio_request_duration_milliseconds_bucket{%s}[%ds])))`
	errorRatio  = `(%s or %s * 0) / %s`

	FlowEdges    = `sum by (source_workload_namespace, source_workload, destination_service_namespace, destination_service_name, response_code) (rate(istio_requests_total{%s}[%ds]))`
	FlowVersions = `sum by (destination_version, response_code) (rate(istio_requests_total{%s}[%ds]))`
)

type MeshFilter struct {
	Namespaces []string
	Service    string
	Seconds    int
}

type MeshExpression struct {
	Metric string
	Unit   string
	Labels map[string]string
	PromQL string
}

func (f MeshFilter) Matchers(extra ...string) string {
	out := []string{`reporter="destination"`}
	if len(f.Namespaces) > 0 {
		out = append(out, "destination_service_namespace=~"+strconv.Quote(strings.Join(f.Namespaces, "|")))
	}
	if f.Service != "" {
		out = append(out, "destination_service_name="+strconv.Quote(f.Service))
	}
	return strings.Join(append(out, extra...), ",")
}

func (f MeshFilter) EdgeMatchers() string {
	if len(f.Namespaces) == 0 {
		return f.Matchers()
	}
	sources := strings.Join(append([]string{unknownNS}, f.Namespaces...), "|")
	return f.Matchers("source_workload_namespace=~" + strconv.Quote(sources))
}

func (f MeshFilter) rate(group, metric string, extra ...string) string {
	return fmt.Sprintf(rateSum, group, metric, f.Matchers(extra...), f.Seconds)
}

func (f MeshFilter) errors(group string) MeshExpression {
	total := f.rate(group, "istio_requests_total")
	failed := f.rate(group, "istio_requests_total", errorCode)
	return MeshExpression{Metric: "error_ratio", Unit: "ratio", PromQL: fmt.Sprintf(errorRatio, failed, total, total)}
}

func (f MeshFilter) traffic(group string) MeshExpression {
	return MeshExpression{Metric: "request_rate", Unit: "req/s", PromQL: f.rate(group, "istio_requests_total")}
}

func (f MeshFilter) latency() []MeshExpression {
	var out []MeshExpression
	for _, q := range [][2]string{{"0.5", "p50"}, {"0.95", "p95"}, {"0.99", "p99"}} {
		out = append(out, MeshExpression{
			Metric: "request_latency", Unit: "ms", Labels: map[string]string{"quantile": q[1]},
			PromQL: fmt.Sprintf(quantile, q[0], byService, f.Matchers(), f.Seconds),
		})
	}
	return out
}

func (f MeshFilter) overview() []MeshExpression {
	total := fmt.Sprintf(`sum(rate(istio_requests_total{%s}[%ds]))`, f.Matchers(), f.Seconds)
	failed := fmt.Sprintf(`sum(rate(istio_requests_total{%s}[%ds]))`, f.Matchers(errorCode), f.Seconds)
	return []MeshExpression{
		{Metric: "request_rate", Unit: "req/s", PromQL: total},
		{Metric: "error_ratio", Unit: "ratio", PromQL: fmt.Sprintf(errorRatio, failed, total, total)},
		{
			Metric: "request_latency", Unit: "ms", Labels: map[string]string{"quantile": "p95"},
			PromQL: fmt.Sprintf(quantileAll, "0.95", f.Matchers(), f.Seconds),
		},
	}
}

func (f MeshFilter) pair(unit string, metrics [2][2]string) []MeshExpression {
	var out []MeshExpression
	for _, m := range metrics {
		out = append(out, MeshExpression{Metric: m[0], Unit: unit, PromQL: f.rate(byService, m[1])})
	}
	return out
}

func MeshSignal(signal string, f MeshFilter) []MeshExpression {
	switch signal {
	case contracts.SignalOverview:
		return f.overview()
	case contracts.SignalTraffic:
		return []MeshExpression{f.traffic(byService)}
	case contracts.SignalLatency:
		return f.latency()
	case contracts.SignalErrors:
		return []MeshExpression{f.errors(byService)}
	case contracts.SignalThroughput:
		return f.pair("B/s", [2][2]string{{"request_bytes", "istio_request_bytes_sum"}, {"response_bytes", "istio_response_bytes_sum"}})
	case contracts.SignalConnections:
		return f.pair("conn/s", [2][2]string{{"tcp_opened", "istio_tcp_connections_opened_total"}, {"tcp_closed", "istio_tcp_connections_closed_total"}})
	}
	return append([]MeshExpression{f.traffic(byService), f.errors(byService)}, f.latency()...)
}

func TraceQL(tenantID, namespace, service string) string {
	clauses := []string{"resource.tenant.id=" + strconv.Quote(tenantID)}
	switch {
	case service != "":
		clauses = append(clauses, fmt.Sprintf(`(resource.service.name=%q || (resource.service.name=%q && resource.k8s.namespace.name=%q))`,
			service+"."+namespace, service, namespace))
	case namespace != "":
		clauses = append(clauses, fmt.Sprintf(`(resource.service.name=~%q || resource.k8s.namespace.name=%q)`, `.+\.`+namespace, namespace))
	}
	return "{" + strings.Join(clauses, " && ") + "}"
}
