/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY HEALTH SERVICE (V.3 role 06, Invariant B)

 1. Role:
    - Derives server, service and dependency health and monitoring coverage from checks, targets and alerts.
 2. Invariants:
    - No data means unknown. A capability is verified only when data arrived. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type sample struct {
	Metric map[string]string
	Value  float64
}

func (s *OperationsService) vector(ctx context.Context, tenantID, source, path string, query url.Values) ([]sample, error) {
	var body struct {
		Data struct {
			Result []struct {
				Metric map[string]string  `json:"metric"`
				Value  [2]json.RawMessage `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := s.d.Monitor.read(ctx, tenantID, source, contracts.SourceRequest{Path: path, Query: query}, &body); err != nil {
		return nil, err
	}
	out := make([]sample, 0, len(body.Data.Result))
	for _, r := range body.Data.Result {
		var text string
		if err := json.Unmarshal(r.Value[1], &text); err != nil {
			return nil, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
		}
		if value, err := strconv.ParseFloat(text, 64); err == nil {
			out = append(out, sample{Metric: r.Metric, Value: value})
		}
	}
	return out, nil
}

func (s *OperationsService) promQuery(ctx context.Context, tenantID, query string, at ...string) ([]sample, error) {
	values := url.Values{"query": {query}}
	if len(at) > 0 {
		values.Set("time", at[0])
	}
	return s.vector(ctx, tenantID, contracts.SourcePrometheus, "/api/v1/query", values)
}

func (s *OperationsService) server(ctx context.Context, tenantID, serverID string) (contracts.ServerInfo, error) {
	if s.d.Servers == nil {
		return contracts.ServerInfo{}, sharedErrors.NewRuleViolationError(contracts.RuleServerDataUnavailable, contracts.MsgServerData)
	}
	info, found, err := s.d.Servers.Server(ctx, tenantID, serverID)
	if err != nil {
		return info, err
	}
	if !found {
		return info, sharedErrors.NewNotFoundError(contracts.MsgResourceNotFound)
	}
	return info, nil
}

func instanceMatcher(host string) string {
	return `instance=~"` + strings.ReplaceAll(host, ".", `\\.`) + `(:[0-9]+)?"`
}

func (s *OperationsService) checkSignals(ctx context.Context, tenantID string, match func(contracts.HealthCheckSpec) bool) ([]contracts.HealthSignal, error) {
	checks, err := s.all(ctx, tenantID, contracts.KindHealthCheck)
	if err != nil {
		return nil, err
	}
	out := []contracts.HealthSignal{}
	for _, c := range checks {
		var spec contracts.HealthCheckSpec
		var status contracts.CheckStatus
		if json.Unmarshal(c.Body, &spec) != nil || json.Unmarshal(c.Status, &status) != nil || !match(spec) {
			continue
		}
		out = append(out, contracts.HealthSignal{Source: contracts.KindHealthCheck, Name: spec.Name, State: status.State})
	}
	return out, nil
}

func (s *OperationsService) sourceSignals(ctx context.Context, tenantID, selector string, matches func(map[string]string) bool) ([]contracts.HealthSignal, error) {
	out := []contracts.HealthSignal{}
	up, err := s.promQuery(ctx, tenantID, "up{"+selector+"}")
	if err != nil && !notConfigured(err) {
		return nil, err
	}
	for _, sm := range up {
		state := contracts.StateUnhealthy
		if sm.Value == 1 {
			state = contracts.StateHealthy
		}
		out = append(out, contracts.HealthSignal{Source: "target", Name: sm.Metric["job"] + "/" + sm.Metric["instance"], State: state})
	}
	alerts, err := s.d.Monitor.Alerts(ctx, tenantID)
	if err != nil && !notConfigured(err) {
		return nil, err
	}
	for _, a := range alerts {
		if a.State != "active" || !matches(a.Labels) {
			continue
		}
		state := contracts.StateDegraded
		if a.Severity == "critical" {
			state = contracts.StateUnhealthy
		}
		out = append(out, contracts.HealthSignal{Source: "alert", Name: a.Name, State: state})
	}
	return out, nil
}

func report(id string, signals []contracts.HealthSignal) contracts.HealthReport {
	return contracts.HealthReport{ID: id, State: rules.Health(signals), Signals: signals}
}

func (s *OperationsService) ServiceHealth(ctx context.Context, tenantID, name string) (contracts.HealthReport, error) {
	if !rules.SafeName(name) {
		return contracts.HealthReport{}, sharedErrors.NewValidationError(contracts.MsgInvalidOperations)
	}
	checks, err := s.checkSignals(ctx, tenantID, func(c contracts.HealthCheckSpec) bool { return c.ServiceName == name })
	if err != nil {
		return contracts.HealthReport{}, err
	}
	rest, err := s.sourceSignals(ctx, tenantID, `job="`+name+`"`, func(l map[string]string) bool { return l["service"] == name || l["job"] == name })
	return report(name, append(checks, rest...)), err
}

func (s *OperationsService) ServerHealth(ctx context.Context, tenantID, serverID string) (contracts.HealthReport, error) {
	var host string
	if s.d.Servers != nil {
		info, err := s.server(ctx, tenantID, serverID)
		if err != nil {
			return contracts.HealthReport{}, err
		}
		host = info.Host
	}
	signals, err := s.checkSignals(ctx, tenantID, func(c contracts.HealthCheckSpec) bool { return c.ServerID == serverID })
	if err != nil || !rules.SafeName(host) {
		return report(serverID, signals), err
	}
	rest, err := s.sourceSignals(ctx, tenantID, instanceMatcher(host), func(l map[string]string) bool {
		name, _, splitErr := net.SplitHostPort(l["instance"])
		return l["instance"] == host || (splitErr == nil && name == host)
	})
	return report(serverID, append(signals, rest...)), err
}

func (s *OperationsService) neighbours(ctx context.Context, tenantID, name, from, to string) ([]contracts.HealthReport, error) {
	if !rules.SafeName(name) {
		return nil, sharedErrors.NewValidationError(contracts.MsgInvalidOperations)
	}
	edges, err := s.promQuery(ctx, tenantID, "count by ("+to+") (traces_service_graph_request_total{"+from+`="`+name+`"})`)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range edges {
		if n := e.Metric[to]; rules.SafeName(n) && n != name {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	out := []contracts.HealthReport{}
	for _, n := range names {
		health, err := s.ServiceHealth(ctx, tenantID, n)
		if err != nil {
			return nil, err
		}
		out = append(out, health)
	}
	return out, nil
}

func (s *OperationsService) DependencyHealth(ctx context.Context, tenantID, name string) (contracts.HealthReport, error) {
	deps, err := s.neighbours(ctx, tenantID, name, "client", "server")
	if err != nil {
		return contracts.HealthReport{}, err
	}
	signals := []contracts.HealthSignal{}
	for _, d := range deps {
		signals = append(signals, contracts.HealthSignal{Source: "dependency", Name: d.ID, State: d.State})
	}
	return report(name, signals), nil
}

func (s *OperationsService) Impact(ctx context.Context, tenantID, name string) (contracts.Impact, error) {
	callers, err := s.neighbours(ctx, tenantID, name, "server", "client")
	return contracts.Impact{Service: name, Callers: callers}, err
}

func coverageOf(name string, verified bool, err error) contracts.Capability {
	switch {
	case err != nil && notConfigured(err):
		return contracts.Capability{Name: name, Status: contracts.CoverageNotConfigured}
	case err != nil || !verified:
		return contracts.Capability{Name: name, Status: contracts.CoverageMissing}
	}
	return contracts.Capability{Name: name, Status: contracts.CoverageVerified}
}

func (s *OperationsService) seen(ctx context.Context, tenantID, name, query string) contracts.Capability {
	out, err := s.promQuery(ctx, tenantID, query)
	return coverageOf(name, len(out) > 0, err)
}

func (s *OperationsService) listed(ctx context.Context, tenantID, source string, request contracts.SourceRequest, field string) (bool, error) {
	var body map[string]json.RawMessage
	if err := s.d.Monitor.read(ctx, tenantID, source, request, &body); err != nil {
		return false, err
	}
	var items []json.RawMessage
	if raw, ok := body[field]; ok {
		if err := json.Unmarshal(raw, &items); err != nil {
			return false, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
		}
	}
	return len(items) > 0, nil
}

func (s *OperationsService) hasResults(ctx context.Context, tenantID, serverID string) contracts.Capability {
	checks, err := s.all(ctx, tenantID, contracts.KindHealthCheck)
	verified := false
	for _, c := range checks {
		var spec contracts.HealthCheckSpec
		var status contracts.CheckStatus
		if json.Unmarshal(c.Body, &spec) == nil && json.Unmarshal(c.Status, &status) == nil && (serverID == "" || spec.ServerID == serverID) {
			verified = verified || status.LastCheckedAt != nil
		}
	}
	return coverageOf(contracts.CapabilityHealthChecks, verified, err)
}

func (s *OperationsService) Coverage(ctx context.Context, tenantID string) (contracts.CoverageReport, error) {
	logs, logsErr := s.listed(ctx, tenantID, contracts.SourceLoki, contracts.SourceRequest{Path: "/loki/api/v1/labels"}, "data")
	traces, tracesErr := s.listed(ctx, tenantID, contracts.SourceTempo, contracts.SourceRequest{Path: "/api/search/tag/service.name/values"}, "tagValues")
	return rules.Coverage("", []contracts.Capability{
		s.seen(ctx, tenantID, contracts.CapabilityHostMetrics, "node_uname_info"),
		s.seen(ctx, tenantID, contracts.CapabilityContainerMetrics, "count(container_last_seen)"),
		coverageOf(contracts.CapabilityLogs, logs, logsErr),
		coverageOf(contracts.CapabilityTraces, traces, tracesErr),
		s.hasResults(ctx, tenantID, ""),
	}), nil
}

func (s *OperationsService) serverLogs(ctx context.Context, tenantID, serverID string) contracts.Capability {
	sources, err := s.all(ctx, tenantID, contracts.KindLogSource)
	if err != nil {
		return coverageOf(contracts.CapabilityLogs, false, err)
	}
	for _, res := range sources {
		var spec contracts.LogSourceSpec
		if json.Unmarshal(res.Body, &spec) != nil || spec.ServerID != serverID || !spec.Enabled {
			continue
		}
		found, listErr := s.listed(ctx, tenantID, contracts.SourceLoki, contracts.SourceRequest{Path: "/loki/api/v1/series", Query: url.Values{"match[]": {spec.Selector}}}, "data")
		if found || listErr != nil {
			return coverageOf(contracts.CapabilityLogs, found, listErr)
		}
	}
	return coverageOf(contracts.CapabilityLogs, false, nil)
}

func (s *OperationsService) ServerCoverage(ctx context.Context, tenantID, serverID string) (contracts.CoverageReport, error) {
	info, err := s.server(ctx, tenantID, serverID)
	if err != nil {
		return contracts.CoverageReport{}, err
	}
	if !rules.SafeName(info.Host) {
		return contracts.CoverageReport{}, sharedErrors.NewRuleViolationError(contracts.RuleServerDataUnavailable, contracts.MsgServerData)
	}
	containers := contracts.Capability{Name: contracts.CapabilityContainerMetrics, Status: contracts.CoverageNotApplicable}
	if info.HasContainers {
		containers = s.seen(ctx, tenantID, contracts.CapabilityContainerMetrics, "count(container_last_seen{"+instanceMatcher(info.Host)+"})")
	}
	return rules.Coverage(serverID, []contracts.Capability{
		s.seen(ctx, tenantID, contracts.CapabilityHostMetrics, "node_uname_info{"+instanceMatcher(info.Host)+"}"),
		containers,
		s.serverLogs(ctx, tenantID, serverID),
		{Name: contracts.CapabilityTraces, Status: contracts.CoverageNotApplicable},
		s.hasResults(ctx, tenantID, serverID),
	}), nil
}

func (s *OperationsService) MetricCoverage(ctx context.Context, tenantID string) (contracts.CoverageReport, error) {
	targets, err := s.d.Monitor.Targets(ctx, tenantID)
	if err != nil {
		return contracts.CoverageReport{}, err
	}
	out := rules.Coverage("", []contracts.Capability{
		s.seen(ctx, tenantID, contracts.CapabilityHostMetrics, "node_uname_info"),
		s.seen(ctx, tenantID, contracts.CapabilityContainerMetrics, "count(container_last_seen)"),
	})
	up, down := 0, 0
	for _, t := range targets {
		if t.Health == "up" {
			up++
		} else {
			down++
		}
	}
	out.TargetsUp, out.TargetsDown = &up, &down
	return out, nil
}

func (s *OperationsService) Recommendations(ctx context.Context, tenantID string) ([]contracts.Recommendation, error) {
	coverage, err := s.Coverage(ctx, tenantID)
	return rules.CoverageAdvice(coverage.Capabilities), err
}
