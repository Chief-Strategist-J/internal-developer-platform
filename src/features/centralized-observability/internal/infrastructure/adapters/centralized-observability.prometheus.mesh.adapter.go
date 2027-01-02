/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH PROMETHEUS ADAPTER (V.3 role 11)

  - Turns Prometheus matrix and vector answers into series, topology and version rows.
  - A missing or non-finite sample is left out: no data is an empty series, never a zero.
*/
package adapters

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	"internal-developer-platform/src/shared/kernel"
)

const vendorPrometheus = "prometheus"

var _ ports.MeshMetricsPort = (*MeshPrometheusAdapter)(nil)

type MeshPrometheusAdapter struct {
	baseURL string
	vendor  vendorClient
}

func NewMeshPrometheusAdapter(baseURL string, client *http.Client, opts VendorOptions) *MeshPrometheusAdapter {
	return &MeshPrometheusAdapter{baseURL: strings.TrimRight(baseURL, "/"), vendor: newVendorClient(vendorPrometheus, client, opts)}
}

type promRow struct {
	Metric map[string]string `json:"metric"`
	Values [][]any           `json:"values"`
	Value  []any             `json:"value"`
}

func (a *MeshPrometheusAdapter) rows(ctx context.Context, tenantID, operation string, q url.Values) ([]promRow, error) {
	raw, err := a.vendor.get(ctx, tenantID, operation, a.baseURL, "/api/v1/"+operation+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var body struct {
		Status string `json:"status"`
		Data   struct {
			Result []promRow `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Status != "success" {
		return nil, portError(kernel.PortErrorUnknown, "prometheus answered an unexpected result", err)
	}
	return body.Data.Result, nil
}

func promSample(pair []any) (contracts.MeshPoint, bool) {
	if len(pair) < 2 {
		return contracts.MeshPoint{}, false
	}
	at, okAt := pair[0].(float64)
	raw, okRaw := pair[1].(string)
	value, err := strconv.ParseFloat(raw, 64)
	if !okAt || !okRaw || err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return contracts.MeshPoint{}, false
	}
	return contracts.MeshPoint{Timestamp: time.Unix(int64(at), 0).UTC(), Value: value}, true
}

func meshSeries(expr queries.MeshExpression, row promRow) (contracts.MeshSeries, bool) {
	labels := maps.Clone(row.Metric)
	if labels == nil {
		labels = map[string]string{}
	}
	maps.Copy(labels, expr.Labels)
	out := contracts.MeshSeries{Metric: expr.Metric, Unit: expr.Unit, Labels: labels, Points: []contracts.MeshPoint{}}
	for _, pair := range row.Values {
		if point, ok := promSample(pair); ok {
			out.Points = append(out.Points, point)
		}
	}
	return out, len(out.Points) > 0
}

func meshFilter(scope ports.MeshScope, window ports.MeshWindow) queries.MeshFilter {
	return queries.MeshFilter{Namespaces: scope.Namespaces, Service: scope.ServiceName, Seconds: int(window.Rate.Seconds())}
}

func (a *MeshPrometheusAdapter) Series(ctx context.Context, scope ports.MeshScope, window ports.MeshWindow, signal string) ([]contracts.MeshSeries, error) {
	out := []contracts.MeshSeries{}
	for _, expr := range queries.MeshSignal(signal, meshFilter(scope, window)) {
		rows, err := a.rows(ctx, scope.TenantID, "query_range", url.Values{
			"query": {expr.PromQL}, "step": {strconv.Itoa(int(window.Step.Seconds()))},
			"start": {strconv.FormatInt(window.From.Unix(), 10)}, "end": {strconv.FormatInt(window.To.Unix(), 10)},
		})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if series, ok := meshSeries(expr, row); ok {
				out = append(out, series)
			}
		}
	}
	return out, nil
}

type meshRate struct{ total, failed float64 }

func (r meshRate) ratio() *float64 {
	if r.total <= 0 {
		return nil
	}
	v := r.failed / r.total
	return &v
}

func (a *MeshPrometheusAdapter) rates(ctx context.Context, tenantID, promQL string, window ports.MeshWindow, key func(map[string]string) string) (map[string]meshRate, map[string]map[string]string, error) {
	rows, err := a.rows(ctx, tenantID, "query", url.Values{"query": {promQL}, "time": {strconv.FormatInt(window.To.Unix(), 10)}})
	if err != nil {
		return nil, nil, err
	}
	rates, labels := map[string]meshRate{}, map[string]map[string]string{}
	for _, row := range rows {
		point, ok := promSample(row.Value)
		if !ok || point.Value <= 0 {
			continue
		}
		id := key(row.Metric)
		rate := rates[id]
		rate.total += point.Value
		if code := row.Metric["response_code"]; len(code) == 3 && code[0] == '5' {
			rate.failed += point.Value
		}
		rates[id], labels[id] = rate, row.Metric
	}
	return rates, labels, nil
}

func edgeKey(m map[string]string) string {
	return contracts.MeshServiceID(m["source_workload_namespace"], m["source_workload"]) + " " +
		contracts.MeshServiceID(m["destination_service_namespace"], m["destination_service_name"])
}

func meshNode(namespace, name string) contracts.MeshNode {
	return contracts.MeshNode{ID: contracts.MeshServiceID(namespace, name), Namespace: namespace, Name: name}
}

func (a *MeshPrometheusAdapter) Topology(ctx context.Context, scope ports.MeshScope, window ports.MeshWindow) (contracts.MeshTopologyView, error) {
	out := contracts.MeshTopologyView{From: window.From, To: window.To, Nodes: []contracts.MeshNode{}, Edges: []contracts.MeshEdge{}}
	f := meshFilter(scope, window)
	f.Seconds = int(window.To.Sub(window.From).Seconds())
	rates, labels, err := a.rates(ctx, scope.TenantID, fmt.Sprintf(queries.FlowEdges, f.EdgeMatchers(), f.Seconds), window, edgeKey)
	if err != nil {
		return out, err
	}
	nodes := map[string]contracts.MeshNode{}
	for _, key := range slices.Sorted(maps.Keys(rates)) {
		m, rate := labels[key], rates[key]
		source := meshNode(m["source_workload_namespace"], m["source_workload"])
		target := meshNode(m["destination_service_namespace"], m["destination_service_name"])
		nodes[source.ID], nodes[target.ID] = source, target
		out.Edges = append(out.Edges, contracts.MeshEdge{SourceID: source.ID, TargetID: target.ID, RequestsPerSecond: &rate.total, ErrorRatio: rate.ratio()})
	}
	out.Nodes = slices.SortedFunc(maps.Values(nodes), func(x, y contracts.MeshNode) int { return cmp.Compare(x.ID, y.ID) })
	if out.Nodes == nil {
		out.Nodes = []contracts.MeshNode{}
	}
	return out, nil
}

func (a *MeshPrometheusAdapter) ServiceVersions(ctx context.Context, scope ports.MeshScope, window ports.MeshWindow) ([]contracts.MeshServiceVersion, error) {
	f := meshFilter(scope, window)
	f.Seconds = int(window.To.Sub(window.From).Seconds())
	version := func(m map[string]string) string { return m["destination_version"] }
	rates, _, err := a.rates(ctx, scope.TenantID, fmt.Sprintf(queries.FlowVersions, f.Matchers(), f.Seconds), window, version)
	if err != nil {
		return nil, err
	}
	out := []contracts.MeshServiceVersion{}
	for _, name := range slices.Sorted(maps.Keys(rates)) {
		rate := rates[name]
		out = append(out, contracts.MeshServiceVersion{Version: name, RequestsPerSecond: &rate.total, ErrorRatio: rate.ratio()})
	}
	return out, nil
}
