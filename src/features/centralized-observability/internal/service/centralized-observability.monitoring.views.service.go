/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING VIEWS (V.3 role 06, G-11)

 1. Role:
    - Typed views over the tenant's sources: Grafana dashboards, Prometheus targets, node_exporter hosts and networks.
 2. Invariants:
    - A scrape URL is never returned: it may carry credentials. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/kernel"
)

func (s *MonitoringService) read(ctx context.Context, tenantID, source string, request contracts.SourceRequest, dst any) error {
	request.Method = methodRead
	response, err := s.call(ctx, tenantID, source, request)
	if err != nil {
		return ownRequest(err)
	}
	return decodeSource(response, dst)
}

func ownRequest(err error) error {
	appErr, ok := sharedErrors.AsApplicationError(err)
	if ok && (appErr.RuleID == contracts.RuleSourceRejected || appErr.Message == contracts.MsgSourceNotFound) {
		return kernel.NewPortError(kernel.PortErrorInternal, contracts.MsgSourceUnreadable, err)
	}
	return err
}

func decodeSource(response contracts.SourceResponse, dst any) error {
	if err := json.Unmarshal(response.Body, dst); err != nil {
		return kernel.NewPortError(kernel.PortErrorInternal, contracts.MsgSourceUnreadable, err)
	}
	return nil
}

func (s *MonitoringService) Dashboards(ctx context.Context, tenantID string) ([]contracts.MonitoringDashboard, error) {
	out := []contracts.MonitoringDashboard{}
	request := contracts.SourceRequest{Path: "/api/search", Query: url.Values{"type": {"dash-db"}}}
	err := s.read(ctx, tenantID, contracts.SourceGrafana, request, &out)
	return out, err
}

func (s *MonitoringService) Targets(ctx context.Context, tenantID string) ([]contracts.MonitoringTarget, error) {
	var body struct {
		Data struct {
			Active []struct {
				Labels     map[string]string `json:"labels"`
				Health     string            `json:"health"`
				LastScrape time.Time         `json:"lastScrape"`
			} `json:"activeTargets"`
		} `json:"data"`
	}
	if err := s.read(ctx, tenantID, contracts.SourcePrometheus, contracts.SourceRequest{Path: "/api/v1/targets"}, &body); err != nil {
		return nil, err
	}
	out := make([]contracts.MonitoringTarget, 0, len(body.Data.Active))
	for _, t := range body.Data.Active {
		out = append(out, contracts.MonitoringTarget{Job: t.Labels["job"], Instance: t.Labels["instance"], Health: t.Health, LastScrape: t.LastScrape.UTC()})
	}
	return out, nil
}

type promResult struct {
	Data struct {
		Result []struct {
			Metric map[string]string    `json:"metric"`
			Values [][2]json.RawMessage `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func (s *MonitoringService) Networks(ctx context.Context, tenantID string) ([]contracts.MonitoringNetwork, error) {
	var body promResult
	request := contracts.SourceRequest{Path: "/api/v1/query", Query: url.Values{"query": {queries.NetworkDevices}}}
	if err := s.read(ctx, tenantID, contracts.SourcePrometheus, request, &body); err != nil {
		return nil, err
	}
	instances := map[string][]string{}
	for _, r := range body.Data.Result {
		instances[r.Metric["device"]] = append(instances[r.Metric["device"]], r.Metric["instance"])
	}
	out := make([]contracts.MonitoringNetwork, 0, len(instances))
	for device, found := range instances {
		slices.Sort(found)
		out = append(out, contracts.MonitoringNetwork{ID: device, Instances: found})
	}
	slices.SortFunc(out, func(a, b contracts.MonitoringNetwork) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

func samplePoints(body promResult) ([]contracts.MetricPoint, error) {
	out := []contracts.MetricPoint{}
	if len(body.Data.Result) == 0 {
		return out, nil
	}
	for _, pair := range body.Data.Result[0].Values {
		var at float64
		var text string
		if err := json.Unmarshal(pair[0], &at); err != nil {
			return nil, kernel.NewPortError(kernel.PortErrorInternal, contracts.MsgSourceUnreadable, err)
		}
		if err := json.Unmarshal(pair[1], &text); err != nil {
			return nil, kernel.NewPortError(kernel.PortErrorInternal, contracts.MsgSourceUnreadable, err)
		}
		value, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		out = append(out, contracts.MetricPoint{Timestamp: time.Unix(int64(at), 0).UTC(), Value: value})
	}
	return out, nil
}

func (s *MonitoringService) series(ctx context.Context, tenantID string, w contracts.MetricWindow, expressions []queries.Expression) ([]contracts.MetricSeries, error) {
	out := make([]contracts.MetricSeries, 0, len(expressions))
	for _, e := range expressions {
		params, err := s.window(w)
		if err != nil {
			return nil, err
		}
		params.Set("query", e.PromQL)
		var body promResult
		if err := s.read(ctx, tenantID, contracts.SourcePrometheus, contracts.SourceRequest{Path: "/api/v1/query_range", Query: params}, &body); err != nil {
			return nil, err
		}
		points, err := samplePoints(body)
		if err != nil {
			return nil, err
		}
		out = append(out, contracts.MetricSeries{Name: e.Name, Unit: e.Unit, Points: points})
	}
	return out, nil
}

func (s *MonitoringService) HostMetrics(ctx context.Context, tenantID, instance string, w contracts.MetricWindow) (contracts.HostMetrics, error) {
	series, err := s.series(ctx, tenantID, w, queries.HostExpressions(instance))
	return contracts.HostMetrics{HostID: instance, Window: w, Series: series}, err
}

func (s *MonitoringService) NetworkMetrics(ctx context.Context, tenantID, device string, w contracts.MetricWindow) (contracts.NetworkMetrics, error) {
	series, err := s.series(ctx, tenantID, w, queries.NetworkExpressions(device))
	return contracts.NetworkMetrics{NetworkID: device, Window: w, Series: series}, err
}
