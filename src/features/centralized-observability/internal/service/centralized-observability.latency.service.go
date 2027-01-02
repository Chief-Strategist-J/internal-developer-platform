/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LATENCY CHART SERVICE (V.3 role 10, BR-LAT-01..05)

 1. Role:
    - Range queries of the mesh latency histogram on the tenant's Prometheus, with the SLO line and the deployments.
 2. Invariants:
    - A source error is returned; unread deployments are flagged, never shown as none. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *OperationsService) latencySeries(ctx context.Context, tenantID string, query url.Values) (map[int64]float64, error) {
	var body struct {
		Data struct {
			Result []struct {
				Values [][2]json.RawMessage `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	request := contracts.SourceRequest{Path: "/api/v1/query_range", Query: query}
	if err := s.d.Monitor.read(ctx, tenantID, contracts.SourcePrometheus, request, &body); err != nil {
		return nil, err
	}
	out := map[int64]float64{}
	for _, series := range body.Data.Result {
		for _, pair := range series.Values {
			var at float64
			var text string
			if json.Unmarshal(pair[0], &at) != nil || json.Unmarshal(pair[1], &text) != nil {
				return nil, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
			}
			if value, err := strconv.ParseFloat(text, 64); err == nil {
				out[int64(at)] = value
			}
		}
	}
	return out, nil
}

func (s *OperationsService) latency(ctx context.Context, tenantID, rangeName, serviceName string) (contracts.LatencyReport, error) {
	report := contracts.LatencyReport{AsOf: time.Now().UTC(), Range: rangeName, ServiceName: serviceName, Changes: []contracts.Change{}}
	window, ok := rules.RangeDuration(rangeName)
	if !ok {
		return report, sharedErrors.NewValidationError(contracts.MsgRangeInvalid).AtQuery("range")
	}
	limits := s.d.Monitor.limits
	report.StepSeconds = rules.LatencyStep(window, limits.DefaultLookback, limits.DefaultStepSeconds, limits.MaxStepSeconds)
	if err := s.latencyPoints(ctx, tenantID, window, &report); err != nil || serviceName == "" {
		return report, err
	}
	return report, s.latencyMarks(ctx, tenantID, window, &report)
}

func (s *OperationsService) latencyPoints(ctx context.Context, tenantID string, window time.Duration, report *contracts.LatencyReport) error {
	to := report.AsOf.Truncate(time.Duration(report.StepSeconds) * time.Second)
	from := to.Add(-window)
	series := [3]map[int64]float64{}
	for i, quantile := range []string{"0.5", "0.95", "0.99"} {
		var err error
		series[i], err = s.latencySeries(ctx, tenantID, url.Values{
			"query": {queries.LatencyQuantile(quantile, report.ServiceName, report.StepSeconds)},
			"start": {from.Add(-window).Format(time.RFC3339)},
			"end":   {to.Format(time.RFC3339)},
			"step":  {strconv.Itoa(report.StepSeconds)},
		})
		if err != nil {
			return err
		}
	}
	report.Points = rules.LatencyGrid(from, to, report.StepSeconds, series)
	report.MedianP95, report.PreviousP95, report.DeltaPercent = rules.CompareP95(series[1], from, to)
	return nil
}

// latencyMarks adds the SLO line and the deployments of the one service.
func (s *OperationsService) latencyMarks(ctx context.Context, tenantID string, window time.Duration, report *contracts.LatencyReport) error {
	ms, err := s.d.Thresholds.LatencyThresholdMs(ctx, tenantID, report.ServiceName)
	if err != nil {
		return err
	}
	if ms > 0 {
		report.ThresholdMs = &ms
	}
	if s.d.Changes == nil {
		return nil
	}
	if changes, err := s.d.Changes.Changes(ctx, tenantID, report.ServiceName, report.AsOf.Add(-window), report.AsOf); err == nil {
		report.Changes, report.ChangesAvailable = append(report.Changes, changes...), true
	}
	return nil
}
