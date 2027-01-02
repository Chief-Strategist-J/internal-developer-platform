/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING SERVICE (V.3 role 06, G-11)

 1. Role:
    - Runs catalog operations against the tenant's saved sources; catalog, integration status and health, named metric queries.
 2. Invariants:
    - The upstream path is the catalog's; path values are escaped and "." and ".." refused; query names are allow-listed.
    - Only match[] may repeat. Zero inline comments below this header.
*/
package service

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

const (
	methodRead  = "GET"
	methodWrite = "POST"
)

type MonitoringDeps struct {
	Resolver ports.ConnectionResolver
	Upstream ports.MonitoringUpstream
	Acks     ports.AlertAckStore
	Limits   contracts.Limits

	Audit       ports.ConnectionAuditor
	Credentials ports.CloudCredentials
	Clouds      map[string]ports.CloudMonitoring
	Flows       ports.FlowSource
}

type MonitoringService struct {
	resolver ports.ConnectionResolver
	upstream ports.MonitoringUpstream
	acks     ports.AlertAckStore
	limits   contracts.Limits

	audit       ports.ConnectionAuditor
	credentials ports.CloudCredentials
	clouds      map[string]ports.CloudMonitoring
	flows       ports.FlowSource
}

func NewMonitoringService(deps MonitoringDeps) *MonitoringService {
	return &MonitoringService{resolver: deps.Resolver, upstream: deps.Upstream, acks: deps.Acks, limits: deps.Limits,
		audit: deps.Audit, credentials: deps.Credentials, clouds: deps.Clouds, flows: deps.Flows}
}

func (s *MonitoringService) Limits() contracts.Limits { return s.limits }

func (s *MonitoringService) call(ctx context.Context, tenantID, source string, request contracts.SourceRequest) (contracts.SourceResponse, error) {
	endpoint, err := s.resolver.Resolve(ctx, tenantID, source)
	if err != nil {
		return contracts.SourceResponse{}, err
	}
	return s.upstream.Call(ctx, tenantID, endpoint, request)
}

func (s *MonitoringService) Run(ctx context.Context, tenantID, source, operation string, given url.Values) (contracts.SourceResponse, error) {
	op, ok := contracts.SourceOperation(source, operation, methodRead)
	if !ok {
		return contracts.SourceResponse{}, sharedErrors.NewNotFoundError(contracts.MsgUnknownOperation)
	}
	path, query, err := bindOperation(op, given)
	if err != nil {
		return contracts.SourceResponse{}, err
	}
	return s.call(ctx, tenantID, source, contracts.SourceRequest{Method: methodRead, Path: path, Query: query})
}

func checkNames(op contracts.MonitoringOperation, given url.Values) error {
	for name, values := range given {
		if !slices.ContainsFunc(op.Params, func(p contracts.MonitoringParam) bool { return p.Name == name }) {
			return sharedErrors.NewValidationError("unknown query parameter")
		}
		if len(values) > 1 && name != "match[]" {
			return sharedErrors.NewValidationError("query parameter " + name + " is repeated").AtQuery(name)
		}
	}
	return nil
}

func bindOperation(op contracts.MonitoringOperation, given url.Values) (string, url.Values, error) {
	if err := checkNames(op, given); err != nil {
		return "", nil, err
	}
	path, query := op.Upstream, url.Values{}
	for _, p := range op.Params {
		value := given.Get(p.Name)
		if p.Required && value == "" {
			return "", nil, sharedErrors.NewValidationError("query parameter " + p.Name + " is required").AtQuery(p.Name)
		}
		if !strings.Contains(op.Upstream, "{"+p.Name+"}") {
			if values, ok := given[p.Name]; ok {
				query[p.Name] = values
			}
			continue
		}
		if value == "." || value == ".." {
			return "", nil, sharedErrors.NewValidationError("query parameter " + p.Name + " is not a valid name").AtQuery(p.Name)
		}
		path = strings.Replace(path, "{"+p.Name+"}", url.PathEscape(value), 1)
	}
	return path, query, nil
}

func notConfigured(err error) bool {
	appErr, ok := sharedErrors.AsApplicationError(err)
	return ok && appErr.RuleID == contracts.RuleSourceNotConfigured
}

func (s *MonitoringService) Integrations(ctx context.Context, tenantID string) ([]contracts.SourceStatus, error) {
	out := make([]contracts.SourceStatus, 0, len(contracts.SourceIDs))
	for _, source := range contracts.SourceIDs {
		_, err := s.resolver.Resolve(ctx, tenantID, source)
		if err != nil && !notConfigured(err) {
			return nil, err
		}
		out = append(out, contracts.SourceStatus{Source: source, Configured: err == nil})
	}
	return out, nil
}

func (s *MonitoringService) Catalog(ctx context.Context, tenantID string) ([]contracts.MonitoringOperation, error) {
	statuses, err := s.Integrations(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := contracts.MonitoringCatalog()
	for i := range out {
		if out[i].Upstream != "" {
			out[i].Configured = slices.Contains(statuses, contracts.SourceStatus{Source: out[i].Source, Configured: true})
		}
	}
	return out, nil
}

func (s *MonitoringService) Health(ctx context.Context, tenantID, source string) (contracts.SourceHealth, error) {
	if !slices.Contains(contracts.SourceIDs, source) {
		return contracts.SourceHealth{}, sharedErrors.NewNotFoundError(contracts.MsgUnknownSource)
	}
	endpoint, err := s.resolver.Resolve(ctx, tenantID, source)
	if err != nil {
		return contracts.SourceHealth{}, err
	}
	out := contracts.SourceHealth{Source: source, Configured: true, Status: contracts.HealthUnknown}
	path := contracts.ProbePath(source)
	if path == "" {
		return out, nil
	}
	out.Status = contracts.HealthHealthy
	if _, err := s.upstream.Call(ctx, tenantID, endpoint, contracts.SourceRequest{Method: methodRead, Path: path}); err != nil {
		out.Status = contracts.HealthUnhealthy
	}
	return out, nil
}

func (s *MonitoringService) window(w contracts.MetricWindow) (url.Values, error) {
	if err := rules.ValidateMetricWindow(w.From, w.To, w.StepSeconds, s.limits.MaxStepSeconds); err != nil {
		return nil, err
	}
	return url.Values{
		"start": {w.From.UTC().Format(time.RFC3339)},
		"end":   {w.To.UTC().Format(time.RFC3339)},
		"step":  {strconv.Itoa(w.StepSeconds)},
	}, nil
}

func (s *MonitoringService) Query(ctx context.Context, tenantID string, q contracts.MetricNameQuery) (contracts.SourceResponse, error) {
	promQL, ok := queries.MonitoringMetrics[q.Metric]
	if !ok {
		return contracts.SourceResponse{}, sharedErrors.NewValidationError("metric is not one of the supported names").At("metric")
	}
	request := contracts.SourceRequest{Method: methodRead, Path: "/api/v1/query", Query: url.Values{}}
	if q.From == nil && q.To == nil && q.StepSeconds != 0 {
		return contracts.SourceResponse{}, sharedErrors.NewValidationError("stepSeconds needs from and to").AtQuery("stepSeconds")
	}
	if q.From != nil || q.To != nil {
		if q.From == nil || q.To == nil {
			return contracts.SourceResponse{}, sharedErrors.NewValidationError("from and to must be sent together").AtQuery("from", "to")
		}
		step := q.StepSeconds
		if step == 0 {
			step = s.limits.DefaultStepSeconds
		}
		params, err := s.window(contracts.MetricWindow{From: *q.From, To: *q.To, StepSeconds: step})
		if err != nil {
			return contracts.SourceResponse{}, err
		}
		request.Path, request.Query = "/api/v1/query_range", params
	}
	request.Query.Set("query", promQL)
	response, err := s.call(ctx, tenantID, contracts.SourcePrometheus, request)
	return response, ownRequest(err)
}
