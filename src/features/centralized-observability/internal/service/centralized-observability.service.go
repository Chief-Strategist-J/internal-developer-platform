/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY SERVICE (V.3 role 06)

 1. Role:
    - Tenant-scoped log search, and trace retrieval with critical-path bottlenecks.
 2. Invariants:
    - Fails closed without a tenant. A trace with no span of the caller's tenant is indistinguishable from a missing one.
    - Stateless; read only.
    - Zero inline comments below this header.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

type ObservabilityService struct {
	logs   ports.LogStore
	traces ports.TraceStore
}

func NewObservabilityService(logs ports.LogStore, traces ports.TraceStore) *ObservabilityService {
	return &ObservabilityService{logs: logs, traces: traces}
}

func (s *ObservabilityService) SearchLogs(ctx context.Context, q contracts.LogQuery) ([]contracts.LogRecord, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.search_logs", func(ctx context.Context) ([]contracts.LogRecord, error) {
		if q.TenantID == "" {
			return nil, instrument.NewError("invalid", "tenant is required", contracts.ErrInvalid)
		}
		return s.logs.SearchLogs(ctx, q)
	})
}

func (s *ObservabilityService) GetTrace(ctx context.Context, tenantID, traceID string) (contracts.Trace, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+".service.get_trace", func(ctx context.Context) (contracts.Trace, error) {
		spans, err := s.traces.FetchSpans(ctx, traceID)
		if err != nil {
			return contracts.Trace{}, err
		}
		own := rules.OwnSpans(spans, tenantID)
		if len(own) == 0 {
			return contracts.Trace{}, instrument.NewError("not_found", "no visible spans", contracts.ErrNotFound)
		}
		return contracts.Trace{TraceID: traceID, Spans: own, Bottlenecks: rules.Bottlenecks(own, contracts.MaxBottlenecks)}, nil
	})
}
