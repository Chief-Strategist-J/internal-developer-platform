/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MESH SERVICE (V.3 role 06)

  - Scopes every mesh read to the namespaces the caller may see, then asks Prometheus, Tempo or Loki.
  - A tenant without a namespace gets an empty answer and no store is queried.
*/
package service

import (
	"context"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/domain/rules"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type MeshPorts struct {
	Metrics ports.MeshMetricsPort
	Traces  ports.MeshTraceSearchPort
	Cluster ports.MeshClusterLookupPort
	Limits  ports.MeshLimitsPort
}

type MeshObservabilityService struct {
	ports    MeshPorts
	logs     *ObservabilityService
	settings contracts.MeshSettings
}

func NewMeshObservabilityService(p MeshPorts, logs *ObservabilityService, settings contracts.MeshSettings) *MeshObservabilityService {
	return &MeshObservabilityService{ports: p, logs: logs, settings: settings}
}

func (s *MeshObservabilityService) Settings() contracts.MeshSettings { return s.settings }

func (s *MeshObservabilityService) CheckCluster(ctx context.Context, clusterID string) error {
	return ruleSpan(ctx, "mesh_cluster", func() error {
		return instrument.Originate("not_found", rules.MeshCluster(clusterID, s.settings.ClusterIDs))
	})
}

func (s *MeshObservabilityService) Limits(ctx context.Context) (contracts.MeshLimits, error) {
	if s.ports.Limits == nil {
		return contracts.MeshLimits{}, instrument.Originate("unavailable", sharedErrors.NewDownstreamUnavailableError("mesh limits are not configured"))
	}
	out, err := meshCall(ctx, "port.mesh_limits.read", s.ports.Limits)
	if err == nil && (out.MaxItems <= 0 || out.MaxWindow <= 0 || out.SampleWindow <= 0) {
		err = instrument.Originate("unavailable", sharedErrors.NewDownstreamUnavailableError("mesh limits are not configured"))
	}
	return out, err
}

func meshCall[T any](ctx context.Context, name string, fn func(context.Context) (T, error)) (T, error) {
	return instrument.SpanResult(ctx, contracts.FeatureName+"."+name, fn)
}

func (s *MeshObservabilityService) scope(ctx context.Context, q contracts.MeshQuery) (ports.MeshScope, bool, error) {
	out := ports.MeshScope{TenantID: q.TenantID, ClusterID: q.ClusterID, ServiceName: q.Service}
	if err := s.CheckCluster(ctx, q.ClusterID); err != nil {
		return out, false, err
	}
	limits, err := s.Limits(ctx)
	if err != nil {
		return out, false, err
	}
	out.MaxItems = limits.MaxItems
	if err := ruleSpan(ctx, "mesh_window", func() error {
		return instrument.Originate("validation", rules.MeshWindow(q, s.settings, limits.MaxWindow))
	}); err != nil {
		return out, false, err
	}
	visible, err := meshCall(ctx, "port.mesh_cluster.namespaces", func(ctx context.Context) ([]string, error) {
		return s.ports.Cluster.Namespaces(ctx, q.TenantID, q.Platform)
	})
	if err != nil {
		return out, false, err
	}
	any := false
	err = ruleSpan(ctx, "mesh_namespaces", func() (e error) {
		out.Namespaces, any, e = rules.MeshNamespaces(q, visible)
		return instrument.Originate("not_found", e)
	})
	return out, any, err
}

func (s *MeshObservabilityService) window(q contracts.MeshQuery) ports.MeshWindow {
	return ports.MeshWindow{From: q.From, To: q.To, Step: q.Step(q.StepSeconds), Rate: q.Step(max(q.StepSeconds, s.settings.DefaultStepSeconds))}
}

func (s *MeshObservabilityService) Series(ctx context.Context, q contracts.MeshQuery, signal string) (contracts.MeshSeriesView, error) {
	return meshCall(ctx, "service.mesh_series", func(ctx context.Context) (contracts.MeshSeriesView, error) {
		out := contracts.MeshSeriesView{From: q.From, To: q.To, Series: []contracts.MeshSeries{}}
		scope, any, err := s.scope(ctx, q)
		if err != nil || !any {
			return out, err
		}
		series, err := meshCall(ctx, "port.mesh_metrics.series", func(ctx context.Context) ([]contracts.MeshSeries, error) {
			return s.ports.Metrics.Series(ctx, scope, s.window(q), signal)
		})
		if err == nil {
			out.Series = series[:min(len(series), scope.MaxItems)]
		}
		return out, err
	})
}

func (s *MeshObservabilityService) Topology(ctx context.Context, q contracts.MeshQuery) (contracts.MeshTopologyView, error) {
	return meshCall(ctx, "service.mesh_topology", func(ctx context.Context) (contracts.MeshTopologyView, error) {
		out := contracts.MeshTopologyView{From: q.From, To: q.To, Nodes: []contracts.MeshNode{}, Edges: []contracts.MeshEdge{}}
		scope, any, err := s.scope(ctx, q)
		if err != nil || !any {
			return out, err
		}
		return meshCall(ctx, "port.mesh_metrics.topology", func(ctx context.Context) (contracts.MeshTopologyView, error) {
			return s.ports.Metrics.Topology(ctx, scope, s.window(q))
		})
	})
}

func (s *MeshObservabilityService) Versions(ctx context.Context, q contracts.MeshQuery) ([]contracts.MeshServiceVersion, error) {
	return meshCall(ctx, "service.mesh_versions", func(ctx context.Context) ([]contracts.MeshServiceVersion, error) {
		scope, any, err := s.scope(ctx, q)
		if err != nil || !any {
			return []contracts.MeshServiceVersion{}, err
		}
		return meshCall(ctx, "port.mesh_metrics.versions", func(ctx context.Context) ([]contracts.MeshServiceVersion, error) {
			return s.ports.Metrics.ServiceVersions(ctx, scope, s.window(q))
		})
	})
}

func (s *MeshObservabilityService) searchTraces(ctx context.Context, q contracts.MeshQuery, scope ports.MeshScope) ([]contracts.MeshTraceSummary, error) {
	if q.Namespace == "" {
		scope.Namespaces = nil
	}
	return meshCall(ctx, "port.mesh_traces.search", func(ctx context.Context) ([]contracts.MeshTraceSummary, error) {
		return s.ports.Traces.SearchTraces(ctx, scope, s.window(q), scope.MaxItems)
	})
}

func (s *MeshObservabilityService) Traces(ctx context.Context, q contracts.MeshQuery) ([]contracts.MeshTraceSummary, error) {
	return meshCall(ctx, "service.mesh_traces", func(ctx context.Context) ([]contracts.MeshTraceSummary, error) {
		scope, any, err := s.scope(ctx, q)
		if err != nil || !any {
			return []contracts.MeshTraceSummary{}, err
		}
		found, err := s.searchTraces(ctx, q, scope)
		limit := s.logs.bounds.MaxAttributeValueBytes
		for i := range found {
			found[i].RootName = rules.BoundText(found[i].RootName, limit)
			found[i].RootService = rules.BoundText(found[i].RootService, limit)
		}
		return found, err
	})
}

func (s *MeshObservabilityService) Logs(ctx context.Context, q contracts.MeshQuery, log contracts.LogQuery) (contracts.LogPage, error) {
	return meshCall(ctx, "service.mesh_logs", func(ctx context.Context) (contracts.LogPage, error) {
		if _, any, err := s.scope(ctx, q); err != nil || !any {
			return contracts.LogPage{}, err
		}
		log.TenantID, log.Service, log.Namespace, log.From, log.To = q.TenantID, q.Service, q.Namespace, q.From, q.To
		page, err := s.logs.SearchLogs(ctx, log)
		for i := range page.Records {
			page.Records[i].Line = rules.BoundText(page.Records[i].Line, s.logs.bounds.MaxAttributeValueBytes)
		}
		return page, err
	})
}

func (s *MeshObservabilityService) TrafficSample(ctx context.Context, scope ports.MeshScope, window ports.MeshWindow) (contracts.MeshTrafficSample, error) {
	return meshCall(ctx, "service.mesh_traffic_sample", func(ctx context.Context) (contracts.MeshTrafficSample, error) {
		if err := s.CheckCluster(ctx, scope.ClusterID); err != nil {
			return contracts.MeshTrafficSample{}, err
		}
		failed, err := s.ports.Metrics.Series(ctx, scope, window, contracts.SignalErrors)
		if err != nil {
			return contracts.MeshTrafficSample{}, err
		}
		latency, err := s.ports.Metrics.Series(ctx, scope, window, contracts.SignalLatency)
		if err != nil {
			return contracts.MeshTrafficSample{}, err
		}
		out, ok := rules.TrafficSample(failed, latency)
		if !ok {
			return out, instrument.Originate("unavailable", sharedErrors.NewDownstreamUnavailableError("no traffic samples for "+scope.ServiceName))
		}
		return out, nil
	})
}
