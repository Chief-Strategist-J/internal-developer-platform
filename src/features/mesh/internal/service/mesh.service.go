/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SERVICE

  - Cluster-wide reads: status, version, capabilities, namespaces, workloads, services and topology.
  - A principal without platform scope only sees namespaces labelled with its tenant.
*/
package service

import (
	"context"
	"slices"
	"strings"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/domain/rules"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type Settings struct {
	ClusterIDs            []string
	ControlPlaneNamespace string
	ControlPlaneSelector  string
	GatewaySelector       string
	ClusterDomain         string
	DefaultWindowSeconds  int
	MaxWindowSeconds      int
	Policy                rules.Policy
}

type MeshService struct {
	cluster   ports.MeshClusterPort
	telemetry ports.MeshTelemetryPort
	audit     ports.MeshAuditPort
	settings  Settings
}

func NewMeshService(cluster ports.MeshClusterPort, telemetry ports.MeshTelemetryPort, audit ports.MeshAuditPort, settings Settings) *MeshService {
	return &MeshService{cluster: cluster, telemetry: telemetry, audit: audit, settings: settings}
}

type view struct {
	namespaces []ports.ClusterNamespace
	visible    map[string]bool
	truncated  bool
}

func traced[T any](ctx context.Context, name string, load func(context.Context) (T, error)) (T, error) {
	var out T
	err := instrument.Span(ctx, contracts.SpanPrefix+".service."+name, func(ctx context.Context) error {
		var err error
		out, err = load(ctx)
		return err
	})
	return out, err
}

func (s *MeshService) checkCluster(scope contracts.Scope) error {
	if !slices.Contains(s.settings.ClusterIDs, scope.ClusterID) {
		return sharedErrors.NewNotFoundError("cluster not found")
	}
	return nil
}

func (s *MeshService) requireMesh(ctx context.Context, scope contracts.Scope) error {
	status, err := s.Status(ctx, scope)
	if err != nil {
		return err
	}
	if !status.Installed {
		return sharedErrors.NewConflictError("Istio is not installed on this cluster")
	}
	return nil
}

func (s *MeshService) Status(ctx context.Context, scope contracts.Scope) (contracts.Status, error) {
	return traced(ctx, "status", func(ctx context.Context) (contracts.Status, error) {
		if err := s.checkCluster(scope); err != nil {
			return contracts.Status{}, err
		}
		control, err := s.components(ctx, s.settings.ControlPlaneSelector, "control-plane")
		if err != nil {
			return contracts.Status{}, err
		}
		gateways, err := s.components(ctx, s.settings.GatewaySelector, "ingress-gateway")
		if err != nil {
			return contracts.Status{}, err
		}
		out := contracts.Status{Installed: len(control) > 0, Components: append(control, gateways...)}
		out.Healthy = out.Installed && !slices.ContainsFunc(out.Components, func(c contracts.Component) bool {
			return c.ReadyReplicas == 0 || c.ReadyReplicas < c.Replicas
		})
		return out, nil
	})
}

func (s *MeshService) components(ctx context.Context, selector, role string) ([]contracts.Component, error) {
	found, err := s.cluster.Deployments(ctx, s.settings.ControlPlaneNamespace, selector)
	out := make([]contracts.Component, 0, len(found))
	for _, d := range found {
		out = append(out, contracts.Component{
			Name: d.Name, Role: role, Image: d.Image, Version: rules.ImageVersion(d.Image),
			Replicas: d.Replicas, ReadyReplicas: d.Ready,
		})
	}
	return out, err
}

func (s *MeshService) ControlPlane(ctx context.Context, scope contracts.Scope) ([]contracts.Component, error) {
	if err := s.requireMesh(ctx, scope); err != nil {
		return nil, err
	}
	status, err := s.Status(ctx, scope)
	return status.Components, err
}

func (s *MeshService) visibleView(ctx context.Context, scope contracts.Scope) (view, error) {
	all, err := s.cluster.Namespaces(ctx)
	out := view{visible: map[string]bool{}, truncated: all.Truncated}
	for _, ns := range all.Items {
		if s.settings.Policy.Visible(scope, ns) {
			out.namespaces = append(out.namespaces, ns)
			out.visible[ns.Name] = true
		}
	}
	slices.SortFunc(out.namespaces, func(a, b ports.ClusterNamespace) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

func (s *MeshService) visiblePods(ctx context.Context, v view) ([]ports.ClusterPod, bool, error) {
	all, err := s.cluster.Pods(ctx, "")
	out := make([]ports.ClusterPod, 0, len(all.Items))
	for _, pod := range all.Items {
		if v.visible[pod.Namespace] {
			out = append(out, pod)
		}
	}
	return out, all.Truncated, err
}

func (s *MeshService) visibleServices(ctx context.Context, v view) ([]contracts.Service, bool, error) {
	all, err := s.cluster.Services(ctx, "")
	enrolled := map[string]bool{}
	for _, ns := range v.namespaces {
		enrolled[ns.Name] = s.settings.Policy.Enrolled(ns)
	}
	out := make([]contracts.Service, 0, len(all.Items))
	for _, svc := range all.Items {
		if v.visible[svc.Namespace] {
			out = append(out, toServiceView(svc, enrolled[svc.Namespace]))
		}
	}
	slices.SortFunc(out, func(a, b contracts.Service) int {
		return strings.Compare(a.Namespace+"/"+a.Name, b.Namespace+"/"+b.Name)
	})
	return out, all.Truncated, err
}

func toServiceView(s ports.ClusterService, enrolled bool) contracts.Service {
	out := contracts.Service{
		ID: contracts.EncodeServiceID(s.Namespace, s.Name), Namespace: s.Namespace, Name: s.Name, Type: s.Type,
		ClusterIP: s.ClusterIP, Selector: s.Selector, Enrolled: enrolled, ResourceVersion: s.ResourceVersion,
		Ports: []contracts.ServicePort{},
	}
	for _, p := range s.Ports {
		out.Ports = append(out.Ports, contracts.ServicePort{Name: p.Name, Port: p.Port, Protocol: p.Protocol, TargetPort: p.TargetPort})
	}
	return out
}

func (s *MeshService) Namespaces(ctx context.Context, scope contracts.Scope) ([]contracts.Namespace, error) {
	return traced(ctx, "namespaces", func(ctx context.Context) ([]contracts.Namespace, error) {
		if err := s.requireMesh(ctx, scope); err != nil {
			return nil, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return nil, err
		}
		pods, _, err := s.visiblePods(ctx, v)
		out := make([]contracts.Namespace, 0, len(v.namespaces))
		for _, ns := range v.namespaces {
			out = append(out, s.settings.Policy.Namespace(ns, pods))
		}
		return out, err
	})
}

func (s *MeshService) Workloads(ctx context.Context, scope contracts.Scope, namespace string) ([]contracts.Workload, error) {
	return traced(ctx, "workloads", func(ctx context.Context) ([]contracts.Workload, error) {
		if err := s.requireMesh(ctx, scope); err != nil {
			return nil, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return nil, err
		}
		pods, _, err := s.visiblePods(ctx, v)
		all := rules.Workloads(pods)
		return slices.DeleteFunc(all, func(w contracts.Workload) bool { return namespace != "" && w.Namespace != namespace }), err
	})
}

func (s *MeshService) Services(ctx context.Context, scope contracts.Scope, namespace string) ([]contracts.Service, error) {
	return traced(ctx, "services", func(ctx context.Context) ([]contracts.Service, error) {
		if err := s.requireMesh(ctx, scope); err != nil {
			return nil, err
		}
		v, err := s.visibleView(ctx, scope)
		if err != nil {
			return nil, err
		}
		all, _, err := s.visibleServices(ctx, v)
		return slices.DeleteFunc(all, func(x contracts.Service) bool { return namespace != "" && x.Namespace != namespace }), err
	})
}
