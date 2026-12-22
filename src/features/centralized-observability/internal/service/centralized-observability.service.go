/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY SERVICE (V.3 role 06)

 1. Role:
    - Tenant-scoped log search with a gap-free continuation, and trace retrieval with bounded, redacted spans and critical-path bottlenecks.
 2. Invariants:
    - Fails closed without a tenant. A trace with no span of the caller's tenant is indistinguishable from a missing one.
    - A vendor "not found" becomes ErrNotFound only for traces; the service never retries (adapters own the single attempt).
    - Stateless; read only.
    - Zero inline comments below this header.
*/
package service

import (
	"context"
	"errors"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/kernel"
)

type ObservabilityService struct {
	logs      ports.LogStore
	traces    ports.TraceStore
	bounds    contracts.TraceBounds
	appLimits contracts.Limits
	prom      ports.MetricsAlertStore
	appLookup ports.ObsAppLookupPort
	docker    ports.DockerHostMetricsPort
}

func NewObservabilityService(logs ports.LogStore, traces ports.TraceStore, bounds contracts.TraceBounds) *ObservabilityService {
	return &ObservabilityService{logs: logs, traces: traces, bounds: bounds}
}

func nextPosition(q contracts.LogQuery, page []contracts.LogRecord) *contracts.LogPosition {
	last := page[len(page)-1]
	skip := 0
	for _, r := range page {
		if r.UnixNanos == last.UnixNanos {
			skip++
		}
	}
	if q.After != nil && skip == len(page) && q.After.LastNanos == last.UnixNanos {
		skip += q.After.Skip
	}
	return &contracts.LogPosition{FromNanos: q.From.UnixNano(), ToNanos: q.To.UnixNano(), LastNanos: last.UnixNanos, LastKey: last.Key, Skip: skip}
}

func (s *ObservabilityService) SearchLogs(ctx context.Context, q contracts.LogQuery) (contracts.LogPage, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.search_logs", func(ctx context.Context) (contracts.LogPage, error) {
		if q.TenantID == "" {
			return contracts.LogPage{}, instrument.NewError("invalid", "tenant is required", contracts.ErrInvalid)
		}
		limit := q.Limit
		q.Limit++
		found, err := s.logs.SearchLogs(ctx, q)
		if err != nil {
			return contracts.LogPage{}, err
		}
		q.Limit = limit
		page := contracts.LogPage{Records: found[:min(limit, len(found))]}
		for i := range page.Records {
			page.Records[i].Line = rules.RedactText(page.Records[i].Line)
		}
		if len(found) > limit {
			page.Next = nextPosition(q, page.Records)
		}
		return page, nil
	})
}

func notFound(err error) bool {
	var port *kernel.PortError
	return errors.As(err, &port) && port.Kind == kernel.PortErrorNotFound
}

func (s *ObservabilityService) GetTrace(ctx context.Context, tenantID, traceID string) (contracts.Trace, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.get_trace", func(ctx context.Context) (contracts.Trace, error) {
		if tenantID == "" {
			return contracts.Trace{}, instrument.NewError("invalid", "tenant is required", contracts.ErrInvalid)
		}
		spans, err := s.traces.FetchSpans(ctx, traceID)
		if notFound(err) {
			return contracts.Trace{}, instrument.NewError("not_found", "no visible spans", contracts.ErrNotFound)
		}
		if err != nil {
			return contracts.Trace{}, err
		}
		own := rules.OwnSpans(spans, tenantID)
		if len(own) == 0 {
			return contracts.Trace{}, instrument.NewError("not_found", "no visible spans", contracts.ErrNotFound)
		}
		bounded, truncated := rules.BoundTrace(own, s.bounds)
		return contracts.Trace{TraceID: traceID, Spans: bounded, Bottlenecks: rules.Bottlenecks(bounded, s.bounds.MaxBottlenecks), Truncated: truncated}, nil
	})
}
