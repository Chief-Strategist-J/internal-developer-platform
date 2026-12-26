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
)

type MeshPorts struct {
	Metrics ports.MeshMetricsPort
	Traces  ports.MeshTraceSearchPort
	Cluster ports.MeshClusterLookupPort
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

func (s *MeshObservabilityService) CheckCluster(clusterID string) error {
	return rules.MeshCluster(clusterID, s.settings.ClusterIDs)
}

func (s *MeshObservabilityService) scope(ctx context.Context, q contracts.MeshQuery) (ports.MeshScope, bool, error) {
	out := ports.MeshScope{TenantID: q.TenantID, ClusterID: q.ClusterID, ServiceName: q.Service}
	if err := s.CheckCluster(q.ClusterID); err != nil {
		return out, false, err
	}
	if err := rules.MeshWindow(q, s.settings); err != nil {
		return out, false, err
	}
	visible, err := instrument.SpanResult(ctx, contracts.FeatureName+".port.mesh_cluster.namespaces", func(ctx context.Context) ([]string, error) {
		return s.ports.Cluster.Namespaces(ctx, q.TenantID, q.Platform)
	})
	if err != nil {
		return out, false, err
	}
	namespaces, any, err := rules.MeshNamespaces(q, visible)
	out.Namespaces = namespaces
	return out, any, err
}

func (s *MeshObservabilityService) window(q contracts.MeshQuery) ports.MeshWindow {
	return ports.MeshWindow{From: q.From, To: q.To, Step: q.Step(q.StepSeconds), Rate: q.Step(max(q.StepSeconds, s.settings.DefaultStepSeconds))}
}

func (s *MeshObservabilityService) Series(ctx context.Context, q contracts.MeshQuery, signal string) (contracts.MeshSeriesView, error) {
	out := contracts.MeshSeriesView{From: q.From, To: q.To, Series: []contracts.MeshSeries{}}
	scope, any, err := s.scope(ctx, q)
	if err != nil || !any {
		return out, err
	}
	series, err := s.ports.Metrics.Series(ctx, scope, s.window(q), signal)
	if err != nil {
		return out, err
	}
	out.Series = series[:min(len(series), s.settings.MaxItems)]
	return out, nil
}

func (s *MeshObservabilityService) Topology(ctx context.Context, q contracts.MeshQuery) (contracts.MeshTopologyView, error) {
	out := contracts.MeshTopologyView{From: q.From, To: q.To, Nodes: []contracts.MeshNode{}, Edges: []contracts.MeshEdge{}}
	scope, any, err := s.scope(ctx, q)
	if err != nil || !any {
		return out, err
	}
	return s.ports.Metrics.Topology(ctx, scope, s.window(q))
}

func (s *MeshObservabilityService) Versions(ctx context.Context, q contracts.MeshQuery) ([]contracts.MeshServiceVersion, error) {
	scope, any, err := s.scope(ctx, q)
	if err != nil || !any {
		return []contracts.MeshServiceVersion{}, err
	}
	return s.ports.Metrics.ServiceVersions(ctx, scope, s.window(q))
}

func (s *MeshObservabilityService) Traces(ctx context.Context, q contracts.MeshQuery) ([]contracts.MeshTraceSummary, error) {
	scope, any, err := s.scope(ctx, q)
	if err != nil || !any {
		return []contracts.MeshTraceSummary{}, err
	}
	found, err := s.ports.Traces.SearchTraces(ctx, scope, s.window(q), s.settings.MaxItems)
	for i := range found {
		found[i].RootName = rules.RedactText(found[i].RootName)
	}
	return found, err
}

func (s *MeshObservabilityService) Logs(ctx context.Context, q contracts.MeshQuery, log contracts.LogQuery) (contracts.LogPage, error) {
	if _, _, err := s.scope(ctx, q); err != nil {
		return contracts.LogPage{}, err
	}
	log.TenantID, log.Service, log.Namespace, log.From, log.To = q.TenantID, q.Service, q.Namespace, q.From, q.To
	return s.logs.SearchLogs(ctx, log)
}
